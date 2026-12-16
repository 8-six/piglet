package agents

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestRunPageShowsFactsTaskAndReport(t *testing.T) {
	v := opened()
	v.Key("\x1b[B")
	v.Data.Runs[1].Error = "boom"
	v.Data.Runs[1].Branch = "fix/tests"
	v.Data.Runs[1].Tool = "agent"
	v.Key("\r")

	text := plain(v.Render(style.Palette{}, area(120, 40), -1))

	for _, want := range []string{
		"general-1 (general)", "done", "Time", "1m00s", "Model", "default", "none yet", "agent", "fix/tests", "boom",
		"Task", "Fix the tests", "Report", "All fixed.",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q\n%s", want, text)
		}
	}
}

func TestModePageShowsToolsTurnsAndDescription(t *testing.T) {
	v := opened()
	v.Data.Modes[1].Tools = []string{"read", "grep"}
	v.Data.Modes[1].MaxTurns = 8

	for range 3 {
		v.Key("\x1b[B")
	}

	v.Key("\r")

	text := plain(v.Render(style.Palette{}, area(120, 40), -1))

	for _, want := range []string{"explore", "subagent", "read, grep", "none", "8 turns", "About", "Searches the code."} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q\n%s", want, text)
		}
	}
}

func TestDetailHelpersSayThingsInWords(t *testing.T) {
	if got := listText(nil, "all"); got != "all" {
		t.Errorf("listText none = %q", got)
	}

	if got := listText([]string{"a", "b"}, "all"); got != "a, b" {
		t.Errorf("listText = %q", got)
	}

	if turnsText(0) != "from settings" || turnsText(1) != "1 turn" || turnsText(5) != "5 turns" {
		t.Error("turnsText")
	}

	if limit(0) != "" || limit(4) != " of 4" {
		t.Errorf("limit: %q %q", limit(0), limit(4))
	}

	if got := firstText(" ", "", "x", "y"); got != "x" {
		t.Errorf("firstText = %q", got)
	}

	if got := tokensText(Run{}); got != "none yet" {
		t.Errorf("tokensText none = %q", got)
	}

	if got := tokensText(Run{Tokens: 12300, Output: 512}); got != "12.3k context · 512 written" {
		t.Errorf("tokensText = %q", got)
	}
}

func TestWrappedCutsAtTheWidth(t *testing.T) {
	rows := wrapped(style.Palette{}, style.FgBase, "one two three four five six", 10)

	if len(rows) < 3 {
		t.Fatalf("wrapped to %d rows", len(rows))
	}

	for _, row := range rows {
		if ansi.StringWidth(row) > 10 {
			t.Errorf("row too wide: %q", row)
		}
	}
}
