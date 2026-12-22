package chat

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

func TestMixState_WordsAndRails(t *testing.T) {
	c := Chat{waitingFor: toolBash}

	for _, tt := range []struct {
		card fe.ToolCard
		word string
		rail style.Token
	}{
		{fe.ToolCard{Name: toolRead, Status: fe.ToolRunning}, "running", style.Accent},
		{fe.ToolCard{Name: toolBash, Status: fe.ToolRunning}, "waiting for you", style.Warning},
		{fe.ToolCard{Name: toolRead, Status: fe.ToolDone}, "", style.Success},
		{fe.ToolCard{Name: toolRead, Status: fe.ToolError}, "failed", style.Error},
		{fe.ToolCard{Name: toolRead, Status: fe.ToolCancelled}, "cancelled", style.Warning},
		{fe.ToolCard{Name: toolRead, Status: fe.ToolError, Output: deniedPrefix + "read call"}, "denied", style.Error},
	} {
		state := c.mixState(tt.card)
		word, _ := c.stateWord(tt.card, state)

		if rail := (cardFrame{state: state}).rail(); word != tt.word || rail != tt.rail {
			t.Errorf("%+v = %q, %q", tt.card, word, rail)
		}
	}

	if (cardFrame{width: 1}).inner() != 1 {
		t.Error("the inner width is below one")
	}
}
