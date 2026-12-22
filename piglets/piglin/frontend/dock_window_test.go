package frontend

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

// askLines is a question whose cursor is on option at.
func askLines(options, at int) []string {
	lines := []string{" Question", "", " Which one?", ""}

	for i := range options {
		cursor := "  "
		if i == at {
			cursor = "→ "
		}

		lines = append(lines, " "+cursor+"option "+strconv.Itoa(i)+".", "     about it")
	}

	return append(lines, "", " ↑/↓ move • enter choose • esc dismiss")
}

func TestDockWindow_FollowsTheCursorAt60x15(t *testing.T) {
	s, h := testSession(t)
	s.columns, s.rows = 60, 15
	insert := func(at int) string {
		o := fe.Overlay{Anchor: dockedAnchor, Width: 58, Lines: askLines(9, at)}
		s.overlay.apply(fe.Op{Kind: fe.Insert, ID: "ask", Node: o})
		_ = s.paint()

		return ansi.Strip(strings.Join(s.painted, "\n"))
	}

	for at := range 9 {
		text := insert(at)
		for _, want := range []string{"→ option " + strconv.Itoa(at) + ".", " more", "╭─ Question", "╰", "esc dismiss"} {
			if !strings.Contains(text, want) {
				t.Errorf("at %d the screen lacks %q:\n%s", at, want, text)
			}
		}
	}

	row := slices.IndexFunc(s.painted, func(line string) bool { return strings.Contains(ansi.Strip(line), "→ option 8.") })
	at := mousePoint{Row: row, Col: 8}

	p, ok := s.paneAt(at)
	if !ok || !s.overlayClick(p, at, 1) || len(h.clicks) != 1 || h.clicks[0].Row != 4+8*2 {
		t.Errorf("clicks = %+v, want row %d", h.clicks, 4+8*2)
	}
}

func TestDockKey_PagesUntilTheNextKey(t *testing.T) {
	s, _ := testSession(t)
	s.columns, s.rows = 60, 15
	o := fe.Overlay{Anchor: dockedAnchor, Width: 58, Lines: askLines(9, 0)}
	s.overlay.apply(fe.Op{Kind: fe.Insert, ID: "ask", Node: o})
	_ = s.paint()

	if !s.dockKey("\x1b[6~") || s.dockTop <= 0 || s.dockKey("x") || s.dockTop != 0 {
		t.Errorf("top = %d", s.dockTop)
	}
}
