package crushagents

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// startSession serves the extension with a project settings file in its workspace and dispatches session_start, so the
// settings are loaded the way a real session loads them.
func startSession(t *testing.T, projectSettings string) *hosttest.Host {
	t.Helper()

	t.Setenv("PI_CODING_AGENT_DIR", t.TempDir())

	host := hosttest.Serve(t, Extension())
	cwd := host.Cwd

	if projectSettings != "" {
		dir := filepath.Join(cwd, ".pi")

		err := os.MkdirAll(dir, 0o750)
		if err != nil {
			t.Fatal(err)
		}

		err = os.WriteFile(filepath.Join(dir, "crush-agents.json"), []byte(projectSettings), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	host.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"})

	return host
}

// The settings' rules gate the main session in crush's permission gate, not here; they only reach subagents.
func TestToolCallEventLeavesTheMainSessionToCrush(t *testing.T) {
	tests := []struct {
		name      string
		settings  string
		tool      string
		wantBlock bool
	}{
		{"no rules allow everything", "", "bash", false},
		{"a settings deny is crush's to enforce", `{"permission":{"bash":"deny"}}`, "bash", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			host := startSession(t, tt.settings)

			resp := host.Event(sdk.EventToolCall, map[string]any{"toolName": tt.tool, "input": map[string]any{}})
			if resp.Error != nil {
				t.Fatalf("handler failed: %s", resp.Error.Message)
			}

			blocked := strings.Contains(string(resp.Result), `"block":true`)
			if blocked != tt.wantBlock {
				t.Errorf("result = %s, want block %v", resp.Result, tt.wantBlock)
			}

			if tt.wantBlock && !strings.Contains(string(resp.Result), tt.tool) {
				t.Errorf("reason does not name the tool: %s", resp.Result)
			}
		})
	}
}

func TestEventsThatChangeNothingReturnNoResult(t *testing.T) {
	host := startSession(t, "")

	for _, event := range []string{sdk.EventToolExecutionStart, sdk.EventSessionShutdown} {
		resp := host.Event(event, map[string]any{})
		if resp.Error != nil || string(resp.Result) != "" && string(resp.Result) != "null" {
			t.Errorf("%s = %s, %v; want no result", event, resp.Result, resp.Error)
		}
	}
}
