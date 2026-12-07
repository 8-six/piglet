package crush

import "testing"

func TestMCPs(t *testing.T) {
	p := prompt{tools: []tool{
		{Name: "mcp__fs__read", Active: true, MCP: true},
		{Name: "mcp__fs__write", Active: true, MCP: true},
		{Name: "mcp__fs__off", MCP: true},
		{Name: "mcp__git__log", Active: true, MCP: true},
		{Name: "read", Active: true},
	}}

	got := p.mcps()
	if len(got) != 2 || got[0] != (mcpState{"fs", 2}) || got[1] != (mcpState{"git", 1}) {
		t.Errorf("mcps = %+v", got)
	}
}

func TestEstimateRoundsUpFourCharactersPerToken(t *testing.T) {
	tests := map[string]int{"": 0, "a": 1, "abcd": 1, "abcde": 2, "12345678": 2}

	for text, want := range tests {
		if got := estimate(text); got != want {
			t.Errorf("estimate(%q) = %d, want %d", text, got, want)
		}
	}
}

func TestIsMCPAndServer(t *testing.T) {
	tests := []struct {
		name, source string
		mcp          bool
		server       string
	}{
		{"mcp__fs__read", "", true, "fs"},
		{"read", "builtin", false, "builtin"},
		{"search", "my-MCP-bridge", true, "my-MCP-bridge"},
	}

	for _, tt := range tests {
		if got := isMCP(tt.name, tt.source); got != tt.mcp {
			t.Errorf("isMCP(%q, %q) = %v, want %v", tt.name, tt.source, got, tt.mcp)
		}

		if got := mcpServer(tt.name, tt.source); got != tt.server {
			t.Errorf("mcpServer(%q, %q) = %q, want %q", tt.name, tt.source, got, tt.server)
		}
	}
}
