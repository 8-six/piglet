package sidebar

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/8-six/pig-crush/frontend/style"
)

func lspRows(p style.Palette, lsps []LSP, width int) []string {
	rows := make([]string, 0, len(lsps))

	for _, lsp := range lsps {
		r := row{title: lsp.Name}

		switch lsp.State {
		case "ready":
			r.icon = p.Fg(style.Success, style.StatusDot)
			r.extra = diagnostics(p, lsp)
		case "starting":
			r.icon, r.desc = p.Fg(style.Warning, style.StatusDot), "starting..."
		case "error":
			r.icon, r.desc = p.Fg(style.Error, style.StatusDot), "error"
			if lsp.Error != "" {
				r.desc += ": " + lsp.Error
			}
		default:
			r.icon, r.desc = p.Fg(style.FgMostSubtle, style.StatusDot), "idle"
		}

		rows = append(rows, r.render(p, width))
	}

	return rows
}

func diagnostics(p style.Palette, lsp LSP) string {
	var parts []string

	if lsp.Errors > 0 {
		parts = append(parts, p.Fg(style.Error, style.ErrorIcon+" "+strconv.Itoa(lsp.Errors)))
	}

	if lsp.Warnings > 0 {
		parts = append(parts, p.Fg(style.Warning, style.WarningIcon+" "+strconv.Itoa(lsp.Warnings)))
	}

	return strings.Join(parts, " ")
}

func lspErrors(lsps []LSP) int {
	total := 0
	for _, lsp := range lsps {
		total += lsp.Errors
	}

	return total
}

func mcpRows(p style.Palette, mcps []MCP, width int) []string {
	rows := make([]string, 0, len(mcps))

	for _, mcp := range mcps {
		desc := fmt.Sprintf("%d tools", mcp.Tools)
		if mcp.Tools == 1 {
			desc = "1 tool"
		}

		rows = append(rows, row{icon: p.Fg(style.Success, style.StatusDot), title: mcp.Name, desc: desc}.render(p, width))
	}

	return rows
}
