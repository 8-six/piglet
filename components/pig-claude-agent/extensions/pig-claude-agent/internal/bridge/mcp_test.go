package bridge

import (
	"context"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

func TestResolveMcpTools_MapsBothWays(t *testing.T) {
	set := resolveMcpTools(map[string]any{"tools": []any{map[string]any{"name": "Read"}, 3}})
	sdk := convert.MCPToolPrefix + "Read"

	if len(set.served) != 1 || set.toSdk["read"] != sdk || set.toPi[sdk] != "Read" {
		t.Errorf("set = %+v", set)
	}
}

func TestBridge_ToolCallHandlerUsesQueuedResultsAndCancels(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	q := newQueryContext()
	handler := b.toolCallHandler(q, "read")
	q.pendingResults["a"] = convert.McpResult{IsError: true}

	got, err := handler(t.Context(), "a", nil)
	if err != nil || !got.IsError || len(q.pendingResults) != 0 {
		t.Errorf("queued = %+v, %v", got, err)
	}

	ctx, cancel := context.WithCancel(t.Context())
	cancel()

	_, err = handler(ctx, "b", nil)
	if err == nil || len(q.pendingToolCalls) != 0 {
		t.Errorf("cancelled: %v, %v", err, q.pendingToolCalls)
	}

	server, err := b.buildMcpServer(nil, q)
	if server != nil || err != nil {
		t.Errorf("no tools = %v, %v", server, err)
	}
}
