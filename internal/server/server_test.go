package server

import (
	"io"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestDisabledPrefixPreservesStderr(t *testing.T) {
	root := t.TempDir()
	script := filepath.Join(root, "hook")
	if err := os.WriteFile(script, []byte("#!/bin/sh\nprintf hook-error >&2\n"), 0755); err != nil {
		t.Fatal(err)
	}
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	defer w.Close()
	originalStderr := os.Stderr
	os.Stderr = w
	defer func() { os.Stderr = originalStderr }()

	h, err := NewHookServer(root, ServerDisablePrefix(true), ServerExecTimeout(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"repository":{"name":"repo","owner":{"login":"owner"}}}`))
	req.Header.Set("X-GitHub-Event", "push")
	req.Header.Set("X-GitHub-Delivery", "delivery")
	response := httptest.NewRecorder()
	h.ServeHTTP(response, req)
	if response.Code != 200 {
		t.Fatalf("unexpected response: %d", response.Code)
	}
	done := make(chan error, 1)
	go func() {
		buf := make([]byte, len("hook-error"))
		_, err := io.ReadFull(r, buf)
		if err == nil && string(buf) != "hook-error" {
			err = io.ErrUnexpectedEOF
		}
		done <- err
	}()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for hook stderr")
	}
}
