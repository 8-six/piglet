package bridge

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
)

// pi-claude-bridge #111: tool-call ids repeat across sessions whenever one copies another's history, so a result routes
// only to its own session's parked query.
func TestToolResultsRouteOnlyWithinTheirPiSession(t *testing.T) {
	b, _, _ := newTestBridge(t, false)
	p := parkedQuery(t, b, "call_1", "pi-parent")

	results := []convert.McpResult{mcpResult("call_1", "file contents", false)}
	if b.contextForToolResults(results, "pi-parent") != p.q {
		t.Fatal("the owning session's result routes to its parked query")
	}

	if b.contextForToolResults(results, "pi-worker") != nil {
		t.Fatal("another session's copy of the result must not enter this session's query")
	}
}
