package hookah

import (
	"bytes"
	"io"
	"sync"
)

// prefixWriter keeps each write together. Partial lines receive a newline so
// output from another stream cannot appear in the middle of a log line.
type prefixWriter struct {
	w      io.Writer
	mu     *sync.Mutex
	prefix func() string
}

func writeAll(w io.Writer, p []byte) (int, error) {
	n, err := w.Write(p)
	if err == nil && n != len(p) {
		err = io.ErrShortWrite
	}
	return n, err
}

func (pw *prefixWriter) Write(p []byte) (int, error) {
	pw.mu.Lock()
	defer pw.mu.Unlock()
	n := 0
	for len(p) > 0 {
		end := bytes.IndexByte(p, '\n')
		if end < 0 {
			end = len(p)
		} else {
			end++
		}
		chunk := p[:end]
		if _, err := writeAll(pw.w, []byte(pw.prefix())); err != nil {
			return n, err
		}
		written, err := writeAll(pw.w, chunk)
		n += written
		if err != nil {
			return n, err
		}
		if chunk[len(chunk)-1] != '\n' {
			if _, err := writeAll(pw.w, []byte("\n")); err != nil {
				return n, err
			}
		}
		p = p[end:]
	}
	return n, nil
}
