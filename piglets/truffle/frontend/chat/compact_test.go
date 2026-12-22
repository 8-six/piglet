package chat

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestToggle_CompactCardsCycleThroughLevels(t *testing.T) {
	card := fe.ToolCard{Name: toolRead, Status: fe.ToolDone, Output: "1\n2\n3\n4\n5"}
	c := Chat{entries: []entry{{id: "a", node: card}}, toolRows: 2}

	for _, want := range []int{levelCut, levelFull, levelHeader} {
		c.Toggle("a")

		if got := c.level("a", card); got != want {
			t.Errorf("level = %d, want %d", got, want)
		}
	}

	card.Status = fe.ToolError
	c.levels = nil

	if c.level("a", card) != levelCut {
		t.Error("a failed call is not open")
	}

	if textWidth(0) != 1 || textWidth(500) != maxText {
		t.Error("the text width is not clamped")
	}
}

func TestChipText_OnlyWithImageBlocks(t *testing.T) {
	const path = "pi-clipboard-12345678-1234-1234-1234-123456789012.png"

	c := Chat{}
	if c.chipText(path) != path {
		t.Error("changed without image blocks")
	}

	c.look.ImageBlocks = true

	got := c.chipText(path)
	if got == path || len(c.chipLines([]string{got})) != 1 {
		t.Errorf("chip = %q", got)
	}
}
