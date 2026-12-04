//go:build unix

package exec

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/donatj/hookah/v4/internal/logging"
)

func TestIsExecFileFollowsRelativeSymlink(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "target")
	requireNoError(t, os.WriteFile(target, []byte("#!/bin/sh\n"), 0700))

	link := filepath.Join(dir, "link")
	requireNoError(t, os.Symlink("target", link))

	isExec, err := isExecFile(link)
	requireNoError(t, err)
	if !isExec {
		t.Fatal("expected an owner-executable symlink target to be executable")
	}
}

func requireNoError(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func TestIsExecFileThroughSymlinkedDirectory(t *testing.T) {
	root := t.TempDir()
	realDir := filepath.Join(root, "real")
	subdir := filepath.Join(realDir, "subdir")
	requireNoError(t, os.MkdirAll(subdir, 0755))
	requireNoError(t, os.WriteFile(filepath.Join(realDir, "target"), []byte("#!/bin/sh\n"), 0700))
	requireNoError(t, os.Symlink("../target", filepath.Join(subdir, "hook")))
	requireNoError(t, os.Symlink(subdir, filepath.Join(root, "alias")))

	isExec, err := isExecFile(filepath.Join(root, "alias", "hook"))
	requireNoError(t, err)
	if !isExec {
		t.Fatal("expected executable target through symlinked parent directory")
	}
}

func TestTimeoutKillsBackgroundChildHoldingOutput(t *testing.T) {
	root := t.TempDir()
	script := filepath.Join(root, "hook")
	marker := filepath.Join(root, "survived")
	requireNoError(t, os.WriteFile(script, []byte("#!/bin/sh\nprintf started\n(sleep 1; printf survived > \"$MARKER\") &\nexit 0\n"), 0755))
	var stdout, stderr bytes.Buffer
	h := NewHookExec(root, strings.NewReader(""), WithStdout(&stdout), WithStderr(&stderr), WithWriterFactory(func(out, err io.Writer, _ string) (io.Writer, io.Writer) {
		a, b := logging.NewPrefixWriterPair(out, err, func() string { return "out: " }, func() string { return "err: " })
		return a, b
	}))
	start := time.Now()
	err := h.execFile(script, h.Data, 200*time.Millisecond, "MARKER="+marker)
	if err == nil || !strings.Contains(err.Error(), "timed out") {
		t.Fatalf("expected timeout, got %v", err)
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("hook did not return promptly: %s", elapsed)
	}
	if got := stdout.String(); got != "out: started" {
		t.Fatalf("unexpected stdout: %q", got)
	}
	time.Sleep(1200 * time.Millisecond)
	if _, err := os.Stat(marker); !os.IsNotExist(err) {
		t.Fatalf("background child survived timeout: %v", err)
	}
}

func TestExecFileSharedOutputWriter(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hook")
	requireNoError(t, os.WriteFile(path, []byte("#!/bin/sh\nprintf stdout &\nprintf stderr >&2 &\nwait\n"), 0755))
	var output bytes.Buffer
	h := NewHookExec("", strings.NewReader(""), WithStdout(&output), WithStderr(&output))
	requireNoError(t, h.execFile(path, h.Data, time.Second))
	if got := output.String(); !strings.Contains(got, "stdout") || !strings.Contains(got, "stderr") {
		t.Fatalf("missing output: %q", got)
	}
}
