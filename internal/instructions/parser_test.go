//go:build unix

package instructions

import (
	"reflect"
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
