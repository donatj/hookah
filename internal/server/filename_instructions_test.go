package server

import (
	"fmt"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type warningLogger struct {
	messages chan string
}

func (l warningLogger) Printf(format string, args ...any) {
	l.messages <- fmt.Sprintf(format, args...)
}

func (l warningLogger) Println(args ...any) {
	l.messages <- fmt.Sprintln(args...)
}

func TestServerLogsInvalidFilenameInstructions(t *testing.T) {
	root := t.TempDir()
	name := "hook{invalid1=value}.sh"
	if err := os.WriteFile(filepath.Join(root, name), []byte("#!/bin/sh\nexit 0\n"), 0755); err != nil {
		t.Fatal(err)
	}
	logger := warningLogger{messages: make(chan string, 2)}
	h, err := NewHookServer(root, ServerErrorLog(logger), ServerExecTimeout(time.Second))
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest("POST", "/", strings.NewReader(`{"repository":{"name":"repo","owner":{"login":"owner"}}}`))
	req.Header.Set("X-GitHub-Event", "push")
	req.Header.Set("X-GitHub-Delivery", "delivery")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("unexpected status %d", rec.Code)
	}
	select {
	case message := <-logger.messages:
		if !strings.Contains(message, "warning: invalid hook filename") || !strings.Contains(message, name) {
			t.Fatalf("unexpected warning %q", message)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for filename warning")
	}
	// The warning is emitted while the delivery holds the server lock.
	h.Lock()
	h.Unlock()
}
