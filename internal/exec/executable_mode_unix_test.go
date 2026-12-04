//go:build unix

package exec

import (
	"os"
	"path/filepath"
	"testing"
)

func TestExecutablePermissionBits(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hook")
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		mode       os.FileMode
		executable bool
	}{
		{0600, false}, {0700, true}, {0070, true}, {0007, true}, {0755, true},
	} {
		if err := os.Chmod(path, tt.mode); err != nil {
			t.Fatal(err)
		}
		got, err := isExecFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if got != tt.executable {
			t.Errorf("mode %04o: got %v, want %v", tt.mode, got, tt.executable)
		}
	}
}
