package crushproviderclaude

import "testing"

func TestDefaultBashTimeout(t *testing.T) {
	bash := func(input map[string]any) map[string]any {
		return map[string]any{"toolName": "bash", "input": input}
	}

	tests := []struct {
		name     string
		data     map[string]any
		provider string
		want     any
	}{
		{"bash without one gets Claude Code's 120", bash(map[string]any{"command": "ls"}), ProviderID, 120},
		{"a given timeout stays", bash(map[string]any{"timeout": 5}), ProviderID, 5},
		{"a background call blocks nothing", bash(map[string]any{"background": true}), ProviderID, nil},
		{"a run_in_background call blocks nothing", bash(map[string]any{"run_in_background": true}), ProviderID, nil},
		{"another provider's model", bash(map[string]any{"command": "ls"}), "openai", nil},
		{"another tool", map[string]any{"toolName": "read", "input": map[string]any{}}, ProviderID, nil},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			changed := defaultBashTimeout(tt.data, tt.provider)
			input, _ := tt.data["input"].(map[string]any)

			if got := input["timeout"]; got != tt.want || changed != (tt.want != nil && got == bashTimeout) {
				t.Errorf("timeout = %v, changed = %t, want %v", got, changed, tt.want)
			}
		})
	}
}

func TestDefaultBashTimeoutNeedsAnInput(t *testing.T) {
	if defaultBashTimeout(map[string]any{"toolName": "bash"}, ProviderID) {
		t.Error("a call with no input was changed")
	}
}
