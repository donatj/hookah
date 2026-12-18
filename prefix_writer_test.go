package hookah

import (
	"bytes"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestPrefixWriterPartialLines(t *testing.T) {
	var output bytes.Buffer
	var mu sync.Mutex
	a := &prefixWriter{w: &output, mu: &mu, prefix: func() string { return "out: " }}
	b := &prefixWriter{w: &output, mu: &mu, prefix: func() string { return "err: " }}
	for _, x := range []struct {
		w io.Writer
		s string
	}{{a, "start"}, {b, "error\n"}, {a, " end\n"}} {
		if _, err := io.WriteString(x.w, x.s); err != nil {
			t.Fatal(err)
		}
	}
	if got := output.String(); got != "out: start\nerr: error\nout:  end\n" {
		t.Fatalf("unexpected output %q", got)
	}
}

type shortWriter struct{}

func (shortWriter) Write(p []byte) (int, error) { return 0, nil }
func TestPrefixWriterShortWrite(t *testing.T) {
	var mu sync.Mutex
	w := &prefixWriter{w: shortWriter{}, mu: &mu, prefix: func() string { return "prefix" }}
	n, err := w.Write([]byte("message"))
	if n != 0 || !errors.Is(err, io.ErrShortWrite) {
		t.Fatalf("got %d, %v", n, err)
	}
}

func TestPrefixedOutputDoesNotWaitForInheritedPipe(t *testing.T) {
	dir := t.TempDir()
	script := filepath.Join(dir, "hook")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nsleep 2 &\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	h := &HookExec{}
	var mu sync.Mutex
	writers := func(_ string, _, _ io.Writer) (io.Writer, io.Writer) {
		makeWriter := func() io.Writer { return &prefixWriter{w: io.Discard, mu: &mu, prefix: func() string { return "" }} }
		return makeWriter(), makeWriter()
	}
	start := time.Now()
	err := h.execFileWithWriters(script, strings.NewReader(""), 200*time.Millisecond, writers)
	if !errors.Is(err, exec.ErrWaitDelay) {
		t.Fatalf("expected pipe wait error, got %v", err)
	}
	if time.Since(start) > time.Second {
		t.Fatalf("waited too long: %s", time.Since(start))
	}
}

func TestPrefixedHookOutput(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "hook")
	if err := os.WriteFile(path, []byte("#!/bin/sh\nprintf 'hello\\n'\nprintf 'problem\\n' >&2\n"), 0755); err != nil {
		t.Fatal(err)
	}
	var stdout, stderr bytes.Buffer
	var mu sync.Mutex
	h := &HookExec{Stdout: &stdout, Stderr: &stderr}
	writers := func(path string, out, errout io.Writer) (io.Writer, io.Writer) {
		if filepath.Base(path) != "hook" {
			t.Errorf("unexpected hook path %s", path)
		}
		return &prefixWriter{w: out, mu: &mu, prefix: func() string { return "out: " }}, &prefixWriter{w: errout, mu: &mu, prefix: func() string { return "err: " }}
	}
	if err := h.execFileWithWriters(path, strings.NewReader(""), time.Second, writers); err != nil {
		t.Fatal(err)
	}
	if stdout.String() != "out: hello\n" || stderr.String() != "err: problem\n" {
		t.Fatalf("stdout %q, stderr %q", stdout.String(), stderr.String())
	}
}
