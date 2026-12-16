package report

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func area(width, rows int) dialog.Area { return dialog.Area{W: width, Rows: rows} }

func ansiPlain(s string) string { return ansi.Strip(s) }

func renderText(v *View, width, rows int) string {
	return ansi.Strip(strings.Join(v.Render(style.Palette{}, area(width, rows)).Lines, "\n"))
}

func TestRenderDrawsTheFrameTitlePaddingAndSharedHints(t *testing.T) {
	v := &View{}
	v.Open(TitleTools)
	v.Tools = []Tool{{Name: "read", Source: "builtin", Active: true, Tokens: 50}}

	text := renderText(v, 100, 40)
	lines := strings.Split(text, "\n")

	if !strings.Contains(lines[1], "Tools ╱╱") {
		t.Errorf("title row = %q, want Tools with the diagonal fill", lines[1])
	}

	if !strings.HasPrefix(lines[3], "│ ● active  ○ inactive") || strings.HasPrefix(lines[3], "│  ") {
		t.Errorf("body row = %q, want one cell of padding before the content", lines[3])
	}

	if !strings.Contains(text, "↑/↓ scroll • pgup/pgdn page • esc close") {
		t.Errorf("shared hint line missing:\n%s", text)
	}
}

func TestRenderShowsScrollInfoAndScrolls(t *testing.T) {
	v := &View{}
	v.Open(TitleTools)

	for i := range 40 {
		name := fmt.Sprintf("tool-%d", i)
		v.Tools = append(v.Tools, Tool{Name: name, Source: "builtin"})
	}

	if first := renderText(v, 80, 20); !strings.Contains(first, "%") {
		t.Errorf("scroll info missing for a long body:\n%s", first)
	}

	if closes, taken := v.Key("\x1b[B"); closes || !taken || v.Offset() != 1 {
		t.Errorf("down: closes %v taken %v offset %d", closes, taken, v.Offset())
	}

	if closes, taken := v.Key("\x1b[F"); closes || !taken || v.Offset() == 0 {
		t.Errorf("end: closes %v taken %v offset %d", closes, taken, v.Offset())
	}
}

func TestKeyClosesOnEscapeEnterAndQAndLeavesCtrlCToPiG(t *testing.T) {
	for _, input := range []string{"\x1b", "\r", "q"} {
		v := &View{}

		if closes, taken := v.Key(input); !closes || !taken {
			t.Errorf("%q: closes %v taken %v; want it to close", input, closes, taken)
		}
	}

	v := &View{}

	if closes, taken := v.Key("\x03"); closes || taken {
		t.Errorf("ctrl+c: closes %v taken %v; want it to reach PiG", closes, taken)
	}
}
