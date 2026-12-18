package hookah

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHookPathValidation(t *testing.T) {
	h := HookExec{RootDir: t.TempDir()}
	tests := []struct {
		name, owner, repo, event, action string
		invalid                          bool
	}{
		{"valid", "owner", "repo", "push", "", false},
		{"valid action", "owner", "repo", "push", "opened", false},
		{"empty owner", "", "repo", "push", "", true},
		{"owner traversal", "../outside", "repo", "push", "", true},
		{"repo separator", "owner", "../other", "push", "", true},
		{"event dot", "owner", "repo", ".", "", true},
		{"action traversal", "owner", "repo", "push", "../other", true},
		{"nul byte", "owner", "repo", "push", "bad\x00value", true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, _, err := h.GetPathExecs(tt.owner, tt.repo, tt.event, tt.action)
			if tt.invalid && !errors.Is(err, ErrPathTraversal) {
				t.Fatalf("expected path error, got %v", err)
			}
			if !tt.invalid && err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestServerRejectsUnsafeHookPath(t *testing.T) {
	h, err := NewHookServer(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{
		`{"repository":{"name":"../repo","owner":{"login":"owner"}}}`,
		`{"repository":{"name":"repo","owner":{"login":"owner"}},"action":"../escape"}`,
	} {
		req := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body))
		req.Header.Set("X-GitHub-Event", "push")
		req.Header.Set("X-GitHub-Delivery", "delivery")
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusBadRequest {
			t.Fatalf("got %d for %s", rec.Code, body)
		}
	}
}
