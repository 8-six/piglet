package bridge

import (
	"slices"
	"testing"
)

func TestBridge_LaunchOptionsIsolateClaudeCode(t *testing.T) {
	h := newHarness(t)
	h.script = func(n int, c *fakeClient) { h.textProcess(n, c, "ok") }
	h.turn(t.Context(), user("hi"))

	opts := h.client(0).opts
	if !opts.ToolsSet || len(opts.Tools) != 0 || opts.PermissionMode != "bypassPermissions" {
		t.Errorf("options = %+v", opts)
	}

	if opts.Settings["includeGitInstructions"] == nil || !slices.Equal(opts.SDKMcpServers, []string{"custom-tools"}) {
		t.Errorf("settings = %v, mcp %v", opts.Settings, opts.SDKMcpServers)
	}

	_, _, err := h.client(0).handlers.OnMcpMessage(t.Context(), "other", nil)
	if err == nil {
		t.Error("an unknown MCP server was served")
	}
}
