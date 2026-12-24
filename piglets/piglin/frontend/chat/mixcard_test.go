package chat

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

func TestMixState_WordsAndMarks(t *testing.T) {
	c := Chat{waitingFor: toolBash}

	for _, tt := range []struct {
		card fe.ToolCard
		word string
		mark icon.Icon
		tint style.Token
	}{
		{fe.ToolCard{Name: toolRead, Status: fe.ToolRunning}, "running", icon.Running, style.Accent},
		{fe.ToolCard{Name: toolBash, Status: fe.ToolRunning}, "waiting for you", icon.Warning, style.Warning},
		{fe.ToolCard{Name: toolRead, Status: fe.ToolDone}, "", icon.Done, style.Success},
		{fe.ToolCard{Name: toolRead, Status: fe.ToolError}, "failed", icon.Failed, style.Danger},
		{fe.ToolCard{Name: toolRead, Status: fe.ToolCancelled}, "cancelled", icon.Warning, style.Warning},
		{
			fe.ToolCard{Name: toolRead, Status: fe.ToolError, Output: deniedPrefix + "read call"},
			"denied", icon.Failed,
			style.Danger,
		},
	} {
		state := c.mixState(tt.card)
		word, _ := c.stateWord(tt.card, state)

		glyph, tint := cardFrame{state: state}.mark()
		if word != tt.word || glyph != tt.mark.String() || tint != tt.tint {
			t.Errorf("%+v = %q, %q, %q", tt.card, word, glyph, tint)
		}
	}

	if (cardFrame{width: 1}).inner() != 1 {
		t.Error("the inner width is below one")
	}
}
