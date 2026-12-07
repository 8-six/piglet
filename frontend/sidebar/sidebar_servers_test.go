package sidebar

import (
	"strings"
	"testing"
)

func TestLSPRowsShowStateAndDiagnostics(t *testing.T) {
	lsps := []LSP{
		{Name: "gopls", State: "ready", Errors: 2, Warnings: 1},
		{Name: "tsserver", State: "starting"},
		{Name: "rust", State: "error", Error: "no binary"},
		{Name: "lua", State: "weird"},
	}

	rows := plain(lspRows(palette(), lsps, 60))
	if len(rows) != 4 {
		t.Fatalf("rows = %d, want one per server", len(rows))
	}

	want := []string{"gopls", "× 2 ⚠ 1"}
	for _, part := range want {
		if !strings.Contains(rows[0], part) {
			t.Errorf("ready row %q lacks %q", rows[0], part)
		}
	}

	for i, part := range []string{"starting...", "error: no binary", "idle"} {
		if !strings.Contains(rows[i+1], part) {
			t.Errorf("row %q lacks %q", rows[i+1], part)
		}
	}
}

func TestDiagnosticsOmitsZeroCounts(t *testing.T) {
	tests := []struct {
		lsp  LSP
		want string
	}{
		{LSP{}, ""},
		{LSP{Errors: 3}, "× 3"},
		{LSP{Warnings: 4}, "⚠ 4"},
		{LSP{Errors: 1, Warnings: 2}, "× 1 ⚠ 2"},
	}

	for _, tt := range tests {
		if got := plain([]string{diagnostics(palette(), tt.lsp)})[0]; got != tt.want {
			t.Errorf("diagnostics(%+v) = %q, want %q", tt.lsp, got, tt.want)
		}
	}
}

func TestLSPErrorsSumsAcrossServers(t *testing.T) {
	if got := lspErrors([]LSP{{Errors: 2}, {Errors: 5, Warnings: 9}, {}}); got != 7 {
		t.Errorf("lspErrors = %d, want 7", got)
	}
}

func TestMCPRowsCountToolsInTheSingular(t *testing.T) {
	rows := plain(mcpRows(palette(), []MCP{{Name: "one", Tools: 1}, {Name: "many", Tools: 5}}, 60))

	if !strings.Contains(rows[0], "1 tool") || strings.Contains(rows[0], "1 tools") {
		t.Errorf("row = %q, want 1 tool", rows[0])
	}

	if !strings.Contains(rows[1], "5 tools") {
		t.Errorf("row = %q, want 5 tools", rows[1])
	}
}
