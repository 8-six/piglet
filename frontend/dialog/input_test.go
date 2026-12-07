package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestInputViewCursorAndSelection(t *testing.T) {
	palette := style.Palette{style.Primary: "#aa00ff", style.OnPrimary: "#ffffff", style.FgBase: "#cccccc"}

	tests := []struct {
		name        string
		in          Input
		wantPlain   string
		wantReverse bool
	}{
		{"cursor at end shows a block cell", Input{Text: "abc", Cursor: 3, Anchor: 3}, "abc ", true},
		{"cursor inside", Input{Text: "abc", Cursor: 1, Anchor: 1}, "abc", true},
		{"selection has no block cursor", Input{Text: "abc", Cursor: 2, Anchor: 0}, "abc", false},
		{"cursor before the text is clamped", Input{Text: "ab", Cursor: -3, Anchor: 0}, "ab", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := tt.in.view(palette, 20)
			if ansi.Strip(got) != tt.wantPlain {
				t.Errorf("view = %q, want %q", ansi.Strip(got), tt.wantPlain)
			}

			if has := strings.Contains(got, "\x1b[7m"); has != tt.wantReverse {
				t.Errorf("reverse-video cursor = %v, want %v", has, tt.wantReverse)
			}
		})
	}
}

func TestInputViewScrollsToKeepTheCursor(t *testing.T) {
	in := Input{Text: "abcdefghij", Cursor: 10, Anchor: 10}

	got := ansi.Strip(in.view(style.Palette{}, 5))

	if ansi.StringWidth(got) > 5 || !strings.HasPrefix(got, "ghij") {
		t.Errorf("view = %q, want the tail of the text that fits 5 cells with the cursor", got)
	}
}
