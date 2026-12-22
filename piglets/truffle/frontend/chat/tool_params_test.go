package chat

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestToolParams_PickTheMainArgument(t *testing.T) {
	for _, tt := range []struct {
		card fe.ToolCard
		want string
	}{
		{fe.ToolCard{Header: "h"}, "h"},
		{fe.ToolCard{Arguments: map[string]any{"url": "u", "x": 1}}, "u"},
		{fe.ToolCard{Arguments: map[string]any{}}, ""},
		{fe.ToolCard{Name: toolCompress, Arguments: map[string]any{"tool_call_ids": []any{1}}}, "1 output"},
		{fe.ToolCard{Name: toolAgent, Arguments: map[string]any{"mode": "plan"}}, "run plan"},
		{fe.ToolCard{Name: "crush_agent_stop", Arguments: map[string]any{"id": "i"}}, "stop i"},
		{fe.ToolCard{Name: toolTodo, Arguments: map[string]any{"todos": []any{
			map[string]any{"status": todoCompleted}, map[string]any{"status": "in_progress", "content": "c"},
		}}}, "1/2 · c"},
	} {
		if got := toolParams(tt.card); got != tt.want {
			t.Errorf("%s %v = %q, want %q", tt.card.Name, tt.card.Arguments, got, tt.want)
		}
	}
}

func TestToolTitle_MapsOrTitleCases(t *testing.T) {
	for name, want := range map[string]string{"ls": "List", "crush_agent": agentTitle, "web_fetch": "Web Fetch"} {
		if got := toolTitle(name); got != want {
			t.Errorf("toolTitle(%q) = %q", name, got)
		}
	}
}
