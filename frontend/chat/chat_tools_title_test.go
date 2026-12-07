package chat

import "testing"

func TestToolTitleAndTodoHeader(t *testing.T) {
	tests := []struct{ name, got, want string }{
		{"read", toolTitle("read"), "View"},
		{"find", toolTitle("find"), "Glob"},
		{"own", toolTitle("lsp_outline"), "Lsp Outline"},
		{"plain", toolTitle("bash"), "Bash"},
		{"todo", todoParams([]any{
			map[string]any{"content": "a", "status": "completed"},
			map[string]any{"content": "b", "status": "in_progress", "activeForm": "Doing b"},
		}), "1/2 · Doing b"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.got != tt.want {
				t.Errorf("got %q, want %q", tt.got, tt.want)
			}
		})
	}
}

func TestToolTitleOfTheAgentToolsIsAgent(t *testing.T) {
	for _, name := range []string{"agent", "crush_agent", "crush_agent_status", "crush_agent_steer", "crush_agent_stop"} {
		if got := toolTitle(name); got != "Agent" {
			t.Errorf("toolTitle(%q) = %q, want Agent", name, got)
		}
	}
}

func TestTitleCaseUppercasesTheFirstLetterOnly(t *testing.T) {
	if got := titleCase("hello wORLD"); got != "Hello wORLD" {
		t.Errorf("titleCase = %q", got)
	}

	if got := titleCase(""); got != "" {
		t.Errorf("titleCase of nothing = %q", got)
	}
}
