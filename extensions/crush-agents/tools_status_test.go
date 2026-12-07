package crushagents

import (
	"fmt"
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

func TestStatusTool(t *testing.T) {
	tool := statusTool(newAgents())

	if tool.Name != subagent.ToolResult {
		t.Errorf("name = %q, want %q", tool.Name, subagent.ToolResult)
	}

	tests := []struct {
		name    string
		params  map[string]any
		want    string
		wantErr bool
	}{
		{"no id lists the runs", map[string]any{}, "No subagents in this session.", false},
		{"unknown id", map[string]any{"id": "ghost"}, `no subagent "ghost"`, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := tool.Execute(sdk.Context{}, tt.params)

			if (err != nil) != tt.wantErr {
				t.Fatalf("error = %v, want error %v", err, tt.wantErr)
			}

			text := fmt.Sprint(got)
			if err != nil {
				text = err.Error()
			}

			if !strings.Contains(text, tt.want) {
				t.Errorf("result = %q, want %q", text, tt.want)
			}
		})
	}
}
