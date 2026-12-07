package frontend

import (
	"slices"
	"testing"

	"github.com/8-six/pig-crush/frontend/keys"
)

func TestFilterKeysTurnOneQueryIntoTheNext(t *testing.T) {
	tests := []struct {
		old, next string
		want      []string
	}{
		{"", "ab", []string{"a", "b"}},
		{"abc", "abd", []string{"\x7f", "d"}},
		{"héllo", "hé", []string{"\x7f", "\x7f", "\x7f"}},
		{"same", "same", []string{}},
	}

	for _, tt := range tests {
		if got := filterKeys(tt.old, tt.next); !slices.Equal(got, tt.want) {
			t.Errorf("filterKeys(%q, %q) = %q, want %q", tt.old, tt.next, got, tt.want)
		}
	}
}

func TestTabDelta(t *testing.T) {
	for _, tt := range []struct {
		key  keys.Key
		want int
	}{
		{keys.Key{Name: keys.Tab}, 1},
		{keys.Key{Name: keys.Tab, Shift: true}, -1},
		{keys.Key{Name: keys.Left}, -1},
		{keys.Key{Name: keys.Right}, 1},
	} {
		if got := tabDelta(tt.key); got != tt.want {
			t.Errorf("tabDelta(%+v) = %d, want %d", tt.key, got, tt.want)
		}
	}
}
