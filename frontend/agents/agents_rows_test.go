package agents

import (
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestListShowsRunsThenModes(t *testing.T) {
	text := plain(opened().Render(style.Palette{}, area(120, 40), -1))

	wants := []string{
		"Agents", "mode plan · 1 running", "explore-2", "find the parser", "running", "12.3k", "1m15s", "general-1", "done",
		"plan", "primary", "active", "enter open", "x stop", "esc close",
	}

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q\n%s", want, text)
		}
	}

	if strings.Index(text, "explore-2") > strings.Index(text, "primary") {
		t.Errorf("runs come first\n%s", text)
	}
}

func TestShortListIsShortDialog(t *testing.T) {
	v := &View{Data: Data{Mode: "default"}, Now: now()}
	v.Open()

	b := v.Render(style.Palette{}, area(120, 40), -1)
	// Title, two section texts wrapped to two lines each, their headers and blanks, and the footer.
	if len(b.Lines) > 11 {
		t.Errorf("an empty report is a short dialog, got %d rows", len(b.Lines))
	}
}

func TestFrameRowsMatchMouseTargets(t *testing.T) {
	palette := style.Palette{style.FgBase: "#ffffff", style.Primary: "#ff0000"}
	labels := []string{"explore-2", "general-1", "plan", "explore"}
	v := opened()

	block := v.Render(palette, area(120, 40), -1)
	if block.List == nil {
		t.Fatal("missing mouse targets")
	}

	for index, label := range labels {
		row := slices.Index(block.List.Rows, strconv.Itoa(index))
		if row < 0 {
			t.Fatalf("missing target for %q", label)
		}

		screenRow := block.List.Top + row
		if !strings.Contains(ansi.Strip(block.Lines[screenRow]), label) {
			t.Errorf("target %d points to %q, want %q", index, ansi.Strip(block.Lines[screenRow]), label)
		}

		hovered := v.Render(palette, area(120, 40), index)
		if index != 0 && hovered.Lines[screenRow] == block.Lines[screenRow] {
			t.Errorf("hover did not highlight %q", label)
		}

		clicked := opened()
		clicked.Click(index)

		if !clicked.Detailed() || clicked.Cursor != index {
			t.Errorf("click %q: detailed %v, cursor %d", label, clicked.Detailed(), clicked.Cursor)
		}
	}
}

func TestStatusTokenColoursEachStatus(t *testing.T) {
	seen := map[style.Token]string{}

	for _, status := range []string{Running, Done, Failed, Queued, Stopped} {
		token := statusToken(status)
		if other, dup := seen[token]; dup {
			t.Errorf("%s and %s share a colour", status, other)
		}

		seen[token] = status
	}

	if statusToken("unknown") != statusToken(Stopped) {
		t.Error("an unknown status is dim like a stopped run")
	}
}

func TestEmptyReportExplainsItself(t *testing.T) {
	v := &View{}
	v.Open()

	text := plain(v.Render(style.Palette{}, area(120, 40), -1))

	for _, want := range []string{"No subagents yet", "crush-agents did not report"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q\n%s", want, text)
		}
	}
}

func TestNarrowEmptyReportWrapsItsSentencesWhole(t *testing.T) {
	v := &View{}
	v.Open()

	text := plain(v.Render(style.Palette{}, area(60, 40), -1))
	flat := strings.Join(strings.Fields(strings.ReplaceAll(text, "│", "")), " ")

	for _, want := range []string{"with @ in the prompt.", "~/.pig/agent/agents and .pi/agents."} {
		if !strings.Contains(flat, want) {
			t.Errorf("the end of an empty-state sentence %q is cut off\n%s", want, text)
		}
	}
}

func TestNarrowListKeepsTheIDAndCutsTheTask(t *testing.T) {
	v := opened()
	v.Data.Runs[0].Description = "a very long task description that cannot fit in a narrow overlay"

	for line := range strings.SplitSeq(plain(v.Render(style.Palette{}, area(60, 40), -1)), "\n") {
		if ansi.StringWidth(line) > 60 {
			t.Errorf("row wider than the window: %q", line)
		}
	}

	if text := plain(v.Render(style.Palette{}, area(60, 40), -1)); !strings.Contains(text, "explore-2") {
		t.Errorf("the id stays\n%s", text)
	}
}
