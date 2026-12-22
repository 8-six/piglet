package trufflecore

import (
	"testing"
)

func TestPrompt_McpServersCountsEachOnce(t *testing.T) {
	t.Parallel()

	p := prompt{tools: []tool{
		{Name: "mcp__a__x", MCP: true},
		{Name: "mcp__a__y", MCP: true},
		{Name: "z", Source: "mcp-b", MCP: true},
		{Name: "read"},
	}}
	if p.mcpServers() != 2 || !isMCP("z", "MCP-b") || isMCP("read", "builtin") || estimate("abcde") != 2 {
		t.Errorf("servers = %d", p.mcpServers())
	}
}
