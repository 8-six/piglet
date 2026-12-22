package bridge

import (
	"regexp"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

func TestBridge_ContextForToolResultsStaysInTheSession(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	q := newQueryContext()
	q.piSessionID = "a"
	q.turnToolCallIDs = []string{"t1"}
	b.registerContext(q)

	results := []convert.McpResult{{}, {ToolCallID: "t1"}}

	if b.contextForToolResults(results, "a") != q || b.contextForToolResults(results, "b") != nil {
		t.Error("results went to the wrong query")
	}

	if b.hasActiveQuery() {
		t.Error("a context with no process counts as active")
	}
}

func TestNewUUID_IsVersion4(t *testing.T) {
	shape := regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`)

	if a, b := newUUID(), newUUID(); !shape.MatchString(a) || a == b {
		t.Errorf("uuids = %q %q", a, b)
	}
}
