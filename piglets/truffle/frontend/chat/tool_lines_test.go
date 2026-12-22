package chat

import (
	"slices"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestCollapse_KeepsOneExtraLine(t *testing.T) {
	lines := []string{"1", "2", "3", "4"}

	if kept, hidden := collapse(lines, 3); hidden != 0 || len(kept) != 4 {
		t.Errorf("one over = %v, %d", kept, hidden)
	}

	if kept, hidden := collapse(lines, 2); hidden != 2 || !slices.Equal(kept, lines[:2]) {
		t.Errorf("head = %v, %d", kept, hidden)
	}

	if kept, hidden := collapseTail(lines, 2); hidden != 2 || !slices.Equal(kept, lines[2:]) {
		t.Errorf("tail = %v, %d", kept, hidden)
	}

	if hiddenHint(3) != "+3 lines · ctrl+o to expand" {
		t.Errorf("hint = %q", hiddenHint(3))
	}
}

func TestToolBody_DropsTheBashTiming(t *testing.T) {
	card := fe.ToolCard{Name: toolBash, Output: "a\nb", Result: []string{"a", "b", "", "Took 1s"}}

	if got := toolBody(card); !slices.Equal(got, []string{"a", "b"}) {
		t.Errorf("body = %q", got)
	}

	card.Result = []string{"x", "b", "", "Took 1s"}
	if got := toolBody(card); len(got) != 4 {
		t.Errorf("unrelated = %q", got)
	}

	if toolBody(fe.ToolCard{}) != nil || toolStatus(fe.ToolCard{Status: fe.ToolError}) != "failed" {
		t.Error("empty card")
	}

	if got := clickRows(card, []string{"a", "b"}); !slices.Equal(got, []int{0, 1}) {
		t.Errorf("card rows = %v", got)
	}
}
