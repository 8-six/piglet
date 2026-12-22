package convert

import "testing"

func TestProviderID_IsClaude(t *testing.T) {
	if ProviderID != "claude" || MCPToolPrefix != "mcp__custom-tools__" {
		t.Errorf("wire names = %q, %q", ProviderID, MCPToolPrefix)
	}
}
