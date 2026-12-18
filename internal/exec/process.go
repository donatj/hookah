//go:build unix

package exec

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"reflect"
	"time"
)

// runHookProcess keeps the process group leader unreaped until wrapped output
// is drained or timeout cancellation has finished.
func runHookProcess(path string, data io.ReadSeeker, timeout time.Duration, stdout, stderr io.Writer, factory WriterFactory, env ...string) (err error) {
	ctx := context.Background()

	var cancel context.CancelFunc
	if timeout > 0 {
		ctx, cancel = context.WithTimeout(ctx, timeout)
	} else {
		cancel = func() {}
	}
	defer cancel()

	cmd := exec.CommandContext(ctx, path)
	configureCommand(cmd, timeout > 0)
	var canceled chan struct{}
	if timeout > 0 {
		canceled = make(chan struct{})
		cancelCommand := cmd.Cancel
		cmd.Cancel = func() error {
			defer close(canceled)
			return cancelCommand()
		}
	}

	if stdout == nil {
		stdout = os.Stdout
	}
	if stderr == nil {
		stderr = os.Stdout
	}
	if factory != nil {
		cmd.Stdout, cmd.Stderr = factory(stdout, stderr, path)
	} else {
		cmd.Stdout, cmd.Stderr = stdout, stderr
	}

	cmd.Env = append(os.Environ(), env...)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return err
	}

	if _, err := data.Seek(0, 0); err != nil {
		_ = stdin.Close()
		return err
	}

	pipes, err := prepareOutputPipes(cmd, timeout > 0)
	if err != nil {
		_ = stdin.Close()
		return err
	}
	defer func() {
		for _, p := range pipes {
			p.close()
		}
	}()

	if err := cmd.Start(); err != nil {
		_ = stdin.Close()
		return err
	}
	results := make(chan error, len(pipes))
	for _, p := range pipes {
		_ = p.writer.Close()
		go func(p *outputPipe) {
			_, copyErr := io.Copy(p.dst, p.reader)
			_ = p.reader.Close()
			results <- copyErr
		}(p)
	}

	defer func() {
		copyErr, timedOut := drainOutputPipes(ctx, canceled, pipes, results)
		waitErr := cmd.Wait()
		if timedOut {
			waitErr = errors.Join(waitErr, ctx.Err())
		}
		if waitErr == nil {
			waitErr = copyErr
		}

		if waitErr != nil && ctx.Err() == context.DeadlineExceeded {
			waitErr = fmt.Errorf("hook timed out after %s: %w", timeout, waitErr)
		}

		switch {
		case err == nil:
			err = waitErr
		case waitErr != nil:
			err = errors.Join(err, waitErr)
		}
	}()

	if _, err := io.Copy(stdin, data); err != nil {
		_ = stdin.Close()
		return err
	}

	// Ignore close error - child may exit early without reading all stdin
	_ = stdin.Close()

	return nil
}

// prepareOutputPipes lets output drain before the process group leader is reaped.
func prepareOutputPipes(cmd *exec.Cmd, timed bool) ([]*outputPipe, error) {
	var pipes []*outputPipe
	if !timed {
		return pipes, nil
	}

	// Match os/exec's single-copy behavior when both streams use one writer.
	sharedWriter := cmd.Stdout != nil && cmd.Stderr != nil && reflect.TypeOf(cmd.Stdout).Comparable() && cmd.Stdout == cmd.Stderr
	for i, dst := range []*io.Writer{&cmd.Stdout, &cmd.Stderr} {
		if i == 1 && sharedWriter && len(pipes) > 0 {
			*dst = pipes[0].writer
			continue
		}
		if _, ok := (*dst).(*os.File); ok || *dst == nil {
			continue
		}
		pipe, err := newOutputPipe(*dst)
		if err != nil {
			for _, p := range pipes {
				p.close()
			}
			return nil, err
		}
		pipes = append(pipes, pipe)
		*dst = pipe.writer
	}
	return pipes, nil
}

func drainOutputPipes(ctx context.Context, canceled <-chan struct{}, pipes []*outputPipe, results <-chan error) (error, bool) {
	var copyErr error
	pending := len(pipes)
	for pending > 0 {
		select {
		case outputErr := <-results:
			copyErr = errors.Join(copyErr, outputErr)
			pending--
		case <-ctx.Done():
			// Cancellation must finish before the group leader is reaped.
			<-canceled
			for _, p := range pipes {
				_ = p.reader.Close()
			}
			for ; pending > 0; pending-- {
				<-results
			}
			return copyErr, true
		}
	}
	return copyErr, false
}

// outputPipe lets the caller drain a wrapped writer before reaping the child.
type outputPipe struct {
	reader *os.File
	writer *os.File
	dst    io.Writer
}

func newOutputPipe(dst io.Writer) (*outputPipe, error) {
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	return &outputPipe{reader: r, writer: w, dst: dst}, nil
}

func (p *outputPipe) close() {
	_ = p.reader.Close()
	_ = p.writer.Close()
}
