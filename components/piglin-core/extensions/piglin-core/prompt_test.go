package piglincore

import (
	"testing"
)

func TestIsMCP_ReadsTheNameAndTheSource(t *testing.T) {
	t.Parallel()

	if !isMCP("mcp__a__x", "") || !isMCP("z", "MCP-b") || isMCP("read", "builtin") {
		t.Error("wrong tools come from an MCP server")
	}
}

func TestEstimate_RoundsUp(t *testing.T) {
	t.Parallel()

	if got := estimate("abcde"); got != 2 {
		t.Errorf("tokens = %d", got)
	}
}
