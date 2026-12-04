//go:build unix

package instructions

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestParserParse(t *testing.T) {
	tests := []struct {
		name    string
		input   string
		want    Instructions
		invalid bool
	}{
		{name: "multiple instructions", input: "foo=bar;group=one;group=two", want: Instructions{{"foo", "bar"}, {"group", "one"}, {"group", "two"}}},
		{name: "empty value", input: "foo=", want: Instructions{{"foo", ""}}},
		{name: "escaped delimiters", input: `foo=a\;b\}c`, want: Instructions{{"foo", "a;b}c"}}},
		{name: "escaped backslash before separator", input: `foo=a\\;bar=b`, want: Instructions{{"foo", `a\`}, {"bar", "b"}}},
		{name: "literal backslash", input: `foo=a\qb`, want: Instructions{{"foo", `a\qb`}}},
		{name: "non-utf8 value", input: "foo=\xff", want: Instructions{{"foo", "\xff"}}},
		{name: "empty input", input: "", invalid: true},
		{name: "missing equals", input: "foo", invalid: true},
		{name: "invalid key", input: "foo1=bar", invalid: true},
		{name: "trailing separator", input: "foo=bar;", invalid: true},
		{name: "unescaped closing brace", input: "foo=bar}", invalid: true},
	}
	parser := NewParser()
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parser.Parse(tt.input)
			if (err != nil) != tt.invalid {
				t.Fatalf("error = %v, invalid = %v", err, tt.invalid)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("got %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestParserErrors(t *testing.T) {
	parser := NewParser()
	for _, tt := range []struct {
		name   string
		parse  func() (Instructions, error)
		want   error
		detail string
	}{
		{name: "invalid key", parse: func() (Instructions, error) { return parser.Parse("one=1;bad2=x") }, want: ErrInvalidInstructionKey, detail: "at byte 6"},
		{name: "unexpected closing brace", parse: func() (Instructions, error) { return parser.Parse("x=abc}") }, want: ErrUnexpectedClosingBrace, detail: "at byte 5"},
		{name: "unclosed filename block", parse: func() (Instructions, error) { return parser.ParseInstructionsFromFilename("hook{x=value") }, want: ErrUnclosedInstructionBlock},
		{name: "invalid key in filename", parse: func() (Instructions, error) { return parser.ParseInstructionsFromFilename("hook{bad1=x}.sh") }, want: ErrInvalidInstructionKey, detail: "at byte 0"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			_, err := tt.parse()
			if !errors.Is(err, tt.want) {
				t.Fatalf("got %v, want error matching %v", err, tt.want)
			}
			if tt.detail != "" && !strings.Contains(err.Error(), tt.detail) {
				t.Fatalf("error %q lacks detail %q", err, tt.detail)
			}
		})
	}
}
