//go:build unix

package instructions

import "testing"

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
