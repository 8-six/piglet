package agents

import (
	"strings"
	"testing"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func now() time.Time { return time.UnixMilli(1_000_000_000) }

func sample() Data {
	ago := func(d time.Duration) int64 { return now().Add(-d).UnixMilli() }

	return Data{
		Mode: "plan",
		Modes: []Mode{
			{
				Name: "plan", Role: "primary", Description: "Plans without changing files.", Active: true,
				Source: "built-in:plan.mode",
			},
			{Name: "explore", Role: "subagent", Description: "Searches the code."},
		},
		Runs: []Run{
			{
				ID: "explore-2", Mode: "explore", Description: "find the parser", Status: Running,
				Started: ago(75 * time.Second), Tokens: 12300, Turns: 3,
			},
			{
				ID: "general-1", Mode: "general", Description: "fix tests", Status: Done,
				Started: ago(5 * time.Minute), Ended: ago(4 * time.Minute), Report: "All fixed.", Prompt: "Fix the tests",
			},
		},
	}
}

func opened() *View {
	v := &View{Data: sample(), Now: now()}
	v.Open()

	return v
}

func plain(b dialog.Block) string { return ansi.Strip(strings.Join(b.Lines, "\n")) }

func TestOpenResetsTheViewButKeepsTheReport(t *testing.T) {
	v := opened()
	v.Key("\x1b[B")
	v.Key("\r")

	if !v.Detailed() || v.Cursor != 1 {
		t.Fatalf("setup: detailed %v, cursor %d", v.Detailed(), v.Cursor)
	}

	v.Open()

	if v.Detailed() || v.Cursor != 0 || len(v.Data.Runs) != 2 || !v.Now.Equal(now()) {
		t.Errorf("open: detailed %v, cursor %d, runs %d", v.Detailed(), v.Cursor, len(v.Data.Runs))
	}
}

func TestTargetNamesTheFocusedItem(t *testing.T) {
	v := opened()

	for _, want := range []string{"explore-2", "general-1", "plan", "explore"} {
		if got := v.Target(); got != want {
			t.Errorf("target = %q, want %q", got, want)
		}

		v.Key("\x1b[B")
	}

	if empty := (&View{}); empty.Target() != "" {
		t.Errorf("an empty report has no target, got %q", empty.Target())
	}
}

func TestTargetOfAnOpenPageFollowsTheReportNotTheCursor(t *testing.T) {
	v := opened()
	v.Key("\x1b[B")
	v.Key("\r")

	v.Data.Runs = append([]Run{{ID: "newer-3"}}, v.Data.Runs...)

	if got := v.Target(); got != "general-1" {
		t.Errorf("the page stays on its run when a newer one arrives, got %q", got)
	}
}

func TestTitleShowsTheModeSummary(t *testing.T) {
	text := plain(opened().Render(style.Palette{}, area(120, 40), -1))
	if !strings.Contains(text, "mode plan · 1 running") {
		t.Errorf("title info\n%s", text)
	}

	bare := &View{}
	bare.Open()

	text = plain(bare.Render(style.Palette{}, area(120, 40), -1))

	if strings.Contains(text, "running") || strings.Contains(text, "mode default") {
		t.Errorf("no mode, no title info\n%s", text)
	}
}

// area is a test pane width cells wide and rows tall, set at the left edge.
func area(w, h int) dialog.Area { return dialog.Area{W: w, Rows: h} }
