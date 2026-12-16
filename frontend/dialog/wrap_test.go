package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestWrapBreaksAtWordBoundaries(t *testing.T) {
	const text = "No quota data yet. Turn on a provider's fetch in the Crush settings, " +
		"or install an extension that publishes it."

	lines := Wrap(style.Palette{}, style.FgMostSubtle, text, 60)
	if len(lines) < 2 {
		t.Fatalf("wrapped to %d lines, want at least two", len(lines))
	}

	plain := make([]string, len(lines))
	for i, line := range lines {
		plain[i] = ansi.Strip(line)
		if width := ansi.StringWidth(plain[i]); width > 60 {
			t.Errorf("line %d is %d cells: %q", i, width, plain[i])
		}
	}

	if got := strings.Join(strings.Fields(strings.Join(plain, " ")), " "); got != text {
		t.Errorf("words were cut: %q, want %q", got, text)
	}
}

func TestWrapBreaksAWordWiderThanTheRow(t *testing.T) {
	lines := Wrap(style.Palette{}, style.FgSubtle, strings.Repeat("x", 70), 60)

	if len(lines) != 2 || ansi.StringWidth(ansi.Strip(lines[0])) != 60 || ansi.StringWidth(ansi.Strip(lines[1])) != 10 {
		t.Errorf("long word rows = %q", lines)
	}
}
