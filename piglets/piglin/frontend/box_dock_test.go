package frontend

import (
	"slices"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
)

func TestLiftHints_TakesTheKeyRow(t *testing.T) {
	body, hints := liftHints([]string{"row", "", "  a x • b y  "})
	if len(body) != 1 || !slices.Equal(hints, []dialog.Hint{{Key: "a", Desc: "x"}, {Key: "b", Desc: "y"}}) {
		t.Errorf("body %q, hints %q", body, hints)
	}

	if body, hints = liftHints([]string{"row", "", " a x", " b y"}); len(body) != 1 || len(hints) != 2 {
		t.Errorf("two rows: body %q, hints %q", body, hints)
	}

	if body, hints = liftHints([]string{"a", "b", "c"}); len(body) != 3 || hints != nil {
		t.Errorf("plain: %q, %q", body, hints)
	}
}

func TestBoxDockLines_PutsTheBoxAroundIt(t *testing.T) {
	s, _ := testSession(t)

	block := s.boxDockLines(fe.Overlay{Lines: []string{"body"}}, 60)
	text := ansi.Strip(strings.Join(block.Lines, "\n"))

	if !strings.Contains(text, "│body ") || boxDockGap() != 1 {
		t.Errorf("box =\n%s", text)
	}

	for _, line := range block.Lines[:len(block.Lines)-1] {
		if ansi.StringWidth(line) != 60 {
			t.Errorf("%q is not as wide as the box", ansi.Strip(line))
		}
	}

	s.localSettings = true

	if !s.floatingOpen() {
		t.Error("the settings dialog does not float")
	}
}
