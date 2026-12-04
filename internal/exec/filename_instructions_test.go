//go:build unix

package exec

import (
	"bytes"
	"io"
	"log"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFilenameInstructionsWarnWithoutStoppingHooks(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{"hook{bad1=yes}.sh", "hook{key=ok}{1=no}.sh", "@@error.catch{bad1=yes}.sh"} {
		if err := os.WriteFile(filepath.Join(root, name), []byte("#!/bin/sh\nprintf 'ran\\n'\n"), 0755); err != nil {
			t.Fatal(err)
		}
	}
	var output, warnings bytes.Buffer
	h := NewHookExec(root, strings.NewReader("payload"), WithStdout(&output), WithStderr(io.Discard), WithErrorLog(log.New(&warnings, "", 0)))
	if err := h.Exec("owner", "repo", "push", "", time.Second); err != nil {
		t.Fatal(err)
	}
	if got := output.String(); got != "ran\nran\n" {
		t.Fatalf("unexpected hook output %q", got)
	}
	got := warnings.String()
	if strings.Count(got, "warning: invalid hook filename") != 2 || !strings.Contains(got, "hook{bad1=yes}.sh") || !strings.Contains(got, "@@error.catch{bad1=yes}.sh") {
		t.Fatalf("unexpected warnings %q", got)
	}
}
