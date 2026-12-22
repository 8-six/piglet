package frontend

import (
	"slices"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
)

func TestBoxModel_ModelThinkingAndNames(t *testing.T) {
	s, _ := testSession(t)
	foot := fe.Footer{Model: "p/m", ThinkingLevel: "low"}

	if provider, model := s.boxModelNames(foot); provider != "p" || model != "m" {
		t.Errorf("names = %q %q", provider, model)
	}

	chips := s.boxModel(foot, 80)
	if len(chips) < 2 || ansi.Strip(chips[0].text) != "p / m" || ansi.Strip(chips[1].text) != "Low" {
		t.Errorf("chips = %+v", chips)
	}

	jobs := fe.Footer{ExtensionStatuses: []string{"bg: 2 jobs · a, b"}}
	if got := bgCommands(jobs); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("commands = %q", got)
	}
}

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
	s.mouse.toast = "saved"

	block := s.boxDockLines(fe.Overlay{Lines: []string{"body"}}, 60)
	text := ansi.Strip(strings.Join(block.Lines, "\n"))

	if !strings.Contains(text, "body") || !strings.Contains(text, "saved") || boxDockGap() != 1 {
		t.Errorf("box =\n%s", text)
	}

	s.localSettings = true

	if !s.floatingOpen() {
		t.Error("the settings dialog does not float")
	}
}
