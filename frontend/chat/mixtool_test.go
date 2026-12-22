package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestMixTarget_ByTool(t *testing.T) {
	for _, tt := range []struct {
		card           fe.ToolCard
		target, detail string
	}{
		{fe.ToolCard{Name: toolAgent, Arguments: map[string]any{"mode": "plan", "description": "d"}}, "plan · d", ""},
		{fe.ToolCard{Name: toolAgent, Arguments: map[string]any{"description": "d"}}, "d", ""},
		{fe.ToolCard{Name: toolTodo, Arguments: map[string]any{"todos": []any{}}}, "0 of 0 done", ""},
		{fe.ToolCard{Name: toolRecall, Arguments: map[string]any{"query": "q"}}, `"q"`, ""},
		{fe.ToolCard{Name: toolRecall, Arguments: map[string]any{"id": "7"}}, "entry 7", ""},
		{fe.ToolCard{Name: toolAsk, Status: fe.ToolRunning}, "waiting for your answer", ""},
		{
			fe.ToolCard{Name: toolAsk, Status: fe.ToolDone, Arguments: map[string]any{"questions": []any{1, 2}}},
			"2 questions", "",
		},
		{
			fe.ToolCard{Name: toolBash, Arguments: map[string]any{"command": "ls", "background": true}},
			"$ ls", "background",
		},
	} {
		if target, detail := mixTarget(tt.card); target != tt.target || detail != tt.detail {
			t.Errorf("%s %v = %q, %q", tt.card.Name, tt.card.Arguments, target, detail)
		}
	}
}

func TestMixTool_StartedWorkShowsItsID(t *testing.T) {
	c := Chat{}

	for output, want := range map[string]string{
		"Started subagent a-1 (explore)": "background · a-1", "Started background job j1. Log: /l": "job · j1",
	} {
		card := fe.ToolCard{Name: toolAgent, Status: fe.ToolDone, Output: output}
		if got := plainText(c.mixTool("x", card, 60)); !strings.Contains(got, want) {
			t.Errorf("card = %q, want %q", got, want)
		}
	}
}
