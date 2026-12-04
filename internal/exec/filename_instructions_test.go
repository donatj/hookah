//go:build unix

package exec

import (
	"bytes"
	"io"
	"log"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func TestParseFilenameInstructions(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     []filenameInstruction
		invalid  bool
	}{
		{name: "no block", filename: "hook.sh"},
		{name: "two keys", filename: "hook{group=foo;bar=baz}.sh", want: []filenameInstruction{{"group", "foo"}, {"bar", "baz"}}},
		{name: "first block only", filename: "hook{group=foo}{other=bar}.sh", want: []filenameInstruction{{"group", "foo"}}},
		{name: "escape delimiters", filename: `hook{message=a\;b\}c}.sh`, want: []filenameInstruction{{"message", "a;b}c"}}},
		{name: "escaped backslash", filename: `hook{message=a\\b}.sh`, want: []filenameInstruction{{"message", `a\b`}}},
		{name: "escaped backslash before separator", filename: `hook{x=a\\;y=b}.sh`, want: []filenameInstruction{{"x", `a\`}, {"y", "b"}}},
		{name: "other backslash preserved", filename: `hook{x=a\qb}.sh`, want: []filenameInstruction{{"x", `a\qb`}}},
		{name: "equals in value", filename: "hook{message=a=b}.sh", want: []filenameInstruction{{"message", "a=b"}}},
		{name: "empty value", filename: "hook{group=}.sh", want: []filenameInstruction{{"group", ""}}},
		{name: "opening brace in value", filename: "hook{x=a{b}.sh", want: []filenameInstruction{{"x", "a{b"}}},
		{name: "repeated keys", filename: "hook{x=one;x=two}.sh", want: []filenameInstruction{{"x", "one"}, {"x", "two"}}},
		{name: "invalid first block", filename: "hook{bad}{valid=yes}.sh", invalid: true},
		{name: "empty key", filename: "hook{=value}.sh", invalid: true},
		{name: "unicode value", filename: "hook{group=🪝}.sh", want: []filenameInstruction{{"group", "🪝"}}},
		{name: "non-utf8 value", filename: "hook{x=\xff}.sh", want: []filenameInstruction{{"x", "\xff"}}},
		{name: "missing equals", filename: "hook{group}.sh", invalid: true},
		{name: "digits in key", filename: "hook{group1=foo}.sh", invalid: true},
		{name: "non-ascii key", filename: "hook{grøup=foo}.sh", invalid: true},
		{name: "space before equals", filename: "hook{group =foo}.sh", invalid: true},
		{name: "unclosed block", filename: "hook{group=foo.sh", invalid: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parseFilenameInstructions(tt.filename)
			if (err != nil) != tt.invalid {
				t.Fatalf("error = %v, invalid = %v", err, tt.invalid)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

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
