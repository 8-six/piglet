package chat

import (
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

func TestTodoParams(t *testing.T) {
	tests := []struct {
		name  string
		todos []any
		want  string
	}{
		{name: "none in progress", todos: []any{map[string]any{"status": "completed"}}, want: "1/1"},
		{
			name:  "active form",
			todos: []any{map[string]any{"status": "in_progress", "content": "Fix", "activeForm": "Fixing"}},
			want:  "0/1 · Fixing",
		},
		{name: "missing text", todos: []any{map[string]any{"status": "in_progress"}}, want: "0/1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := todoParams(tt.todos); got != tt.want {
				t.Errorf("todoParams = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAgentSummary(t *testing.T) {
	for _, tt := range []struct{ name, action, id, want string }{
		{"agent", "run", "worker", "run worker"},
		{"agent", "status", "123", "status 123"},
		{"crush_agent_stop", "", "123", "stop 123"},
	} {
		card := fe.ToolCard{Name: tt.name, Arguments: map[string]any{"action": tt.action, "id": tt.id}}
		if got := toolParams(card); got != tt.want || toolTitle(tt.name) != "Agent" {
			t.Errorf("%s: title %q, summary %q, want Agent, %q", tt.name, toolTitle(tt.name), got, tt.want)
		}
	}
}

func TestToolParamsPicksTheMainArgument(t *testing.T) {
	tests := []struct {
		name string
		card fe.ToolCard
		want string
	}{
		{"streaming arguments use PiG's header", fe.ToolCard{Name: "bash", Header: "bash ls"}, "bash ls"},
		{"command", fe.ToolCard{Name: "bash", Arguments: map[string]any{"command": "ls  -la\n"}}, "ls -la"},
		{"path over query", fe.ToolCard{Name: "x", Arguments: map[string]any{"query": "q", "path": "/a"}}, "/a"},
		{"no known argument", fe.ToolCard{Name: "x", Arguments: map[string]any{"other": "v"}}, ""},
		{"empty main argument is skipped", fe.ToolCard{Name: "x", Arguments: map[string]any{"command": "", "url": "u"}}, "u"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := toolParams(tt.card); got != tt.want {
				t.Errorf("toolParams = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestAgentParamsDefaultsToRun(t *testing.T) {
	card := fe.ToolCard{Name: "agent", Arguments: map[string]any{"mode": "plan", "id": "w1"}}
	if got := toolParams(card); got != "run plan" {
		t.Errorf("toolParams = %q, want %q", got, "run plan")
	}
}
