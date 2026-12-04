//go:build unix

package instructions

import (
	"reflect"
	"testing"
)

func TestInstructionsGet(t *testing.T) {
	instructions := Instructions{
		{Key: "group", Value: "first"},
		{Key: "other", Value: "value"},
		{Key: "group", Value: "last"},
		{Key: "empty", Value: ""},
		{Key: "cleared", Value: "value"},
		{Key: "cleared", Value: ""},
	}
	for _, tt := range []struct {
		key  string
		want string
	}{
		{key: "group", want: "last"},
		{key: "other", want: "value"},
		{key: "empty"},
		{key: "cleared"},
		{key: "Group"},
		{key: "missing"},
	} {
		t.Run(tt.key, func(t *testing.T) {
			if got := instructions.Get(tt.key); got != tt.want {
				t.Fatalf("got %q, want %q", got, tt.want)
			}
		})
	}
	var empty Instructions
	if got := empty.Get("group"); got != "" {
		t.Fatalf("got %q from a nil instruction list", got)
	}
}

func TestParseInstructionsFromFilename(t *testing.T) {
	tests := []struct {
		name     string
		filename string
		want     Instructions
		invalid  bool
	}{
		{name: "no block", filename: "hook.sh"},
		{name: "two keys", filename: "hook{group=foo;bar=baz}.sh", want: Instructions{{"group", "foo"}, {"bar", "baz"}}},
		{name: "first block only", filename: "hook{group=foo}{other=bar}.sh", want: Instructions{{"group", "foo"}}},
		{name: "escape delimiters", filename: `hook{message=a\;b\}c}.sh`, want: Instructions{{"message", "a;b}c"}}},
		{name: "escaped backslash", filename: `hook{message=a\\b}.sh`, want: Instructions{{"message", `a\b`}}},
		{name: "escaped backslash before separator", filename: `hook{x=a\\;y=b}.sh`, want: Instructions{{"x", `a\`}, {"y", "b"}}},
		{name: "escaped backslash before closing brace", filename: `hook{x=a\\}.sh`, want: Instructions{{"x", `a\`}}},
		{name: "escaped backslash and closing brace", filename: `hook{x=a\\\}b}.sh`, want: Instructions{{"x", `a\}b`}}},
		{name: "other backslash preserved", filename: `hook{x=a\qb}.sh`, want: Instructions{{"x", `a\qb`}}},
		{name: "equals in value", filename: "hook{message=a=b}.sh", want: Instructions{{"message", "a=b"}}},
		{name: "empty value", filename: "hook{group=}.sh", want: Instructions{{"group", ""}}},
		{name: "opening brace in value", filename: "hook{x=a{b}.sh", want: Instructions{{"x", "a{b"}}},
		{name: "repeated keys", filename: "hook{x=one;x=two}.sh", want: Instructions{{"x", "one"}, {"x", "two"}}},
		{name: "invalid first block", filename: "hook{bad}{valid=yes}.sh", invalid: true},
		{name: "empty key", filename: "hook{=value}.sh", invalid: true},
		{name: "unicode value", filename: "hook{group=🪝}.sh", want: Instructions{{"group", "🪝"}}},
		{name: "non-utf8 value", filename: "hook{x=\xff}.sh", want: Instructions{{"x", "\xff"}}},
		{name: "missing equals", filename: "hook{group}.sh", invalid: true},
		{name: "digits in key", filename: "hook{group1=foo}.sh", invalid: true},
		{name: "non-ascii key", filename: "hook{grøup=foo}.sh", invalid: true},
		{name: "space before equals", filename: "hook{group =foo}.sh", invalid: true},
		{name: "unclosed block", filename: "hook{group=foo.sh", invalid: true},
	}
	parser := NewParser()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parser.ParseInstructionsFromFilename(tt.filename)
			if (err != nil) != tt.invalid {
				t.Fatalf("error = %v, invalid = %v", err, tt.invalid)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}
