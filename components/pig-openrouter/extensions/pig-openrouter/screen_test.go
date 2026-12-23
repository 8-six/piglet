package pigopenrouter

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/page"
)

func TestKeyOf(t *testing.T) {
	t.Parallel()

	for input, want := range map[string]page.Key{
		"\x1b[A": page.Up, "\t": page.Right, "\x1b[Z": page.Left, "\r": page.Enter, "\x1b": page.Escape,
		"\x7f":    page.Backspace,
		"\x1b[3~": page.Delete, "z": page.Text, " ": page.Text, "é": page.Text, "\x01": page.None,
	} {
		if got, _ := keyOf(input); got != want {
			t.Errorf("keyOf(%q) = %d, want %d", input, got, want)
		}
	}
}
