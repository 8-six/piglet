package bridge

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

func TestMapToolArgs_RenamesToPiNames(t *testing.T) {
	got := mapToolArgs("edit", map[string]any{"file_path": "/a", "old_string": "o", "oldText": "kept", "x": 1})
	if got["path"] != "/a" || got["oldText"] != "kept" || got["x"] != 1 || len(got) != 3 {
		t.Errorf("args = %v", got)
	}

	if mapToolArgs("Bash", map[string]any{})["timeout"] != 120 {
		t.Error("bash lacks its default timeout")
	}

	if mapToolArgs("bash", map[string]any{"timeout": 5.0})["timeout"] != 5.0 {
		t.Error("the timeout was replaced")
	}
}

func TestPiToolNameFor_IgnoresCase(t *testing.T) {
	names := map[string]string{"mcp__x__read": "read"}

	if got, ok := piToolNameFor("MCP__X__Read", names); !ok || got != "read" {
		t.Errorf("name = %q, %v", got, ok)
	}

	if _, ok := piToolNameFor("Task", names); ok {
		t.Error("a native tool was mapped")
	}
}

func TestQueryContext_ClaimsParkedAndQueuesTheRest(t *testing.T) {
	q := newQueryContext()
	q.pendingToolCalls["a"] = PendingToolCall{ToolName: "read"}

	releases, logs := q.claimResultsLocked([]convert.McpResult{{ToolCallID: "a"}, {ToolCallID: "b"}, {}}, 3)

	if len(releases) != 1 || len(q.pendingToolCalls) != 0 || len(q.pendingResults) != 1 || len(logs) != 4 {
		t.Errorf("releases = %v, pending = %v, logs = %q", releases, q.pendingResults, logs)
	}
}
