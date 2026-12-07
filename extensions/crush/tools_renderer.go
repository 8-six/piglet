package crush

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
)

// bodies are the tools with a body of their own. Every other tool keeps the plain output PiG reports.
//
//nolint:gochecknoglobals // read-only table
var bodies = map[string]cards.Body{
	"bash":               bashBody,
	"read":               readBody,
	"write":              writeBody,
	"edit":               editBody,
	"grep":               cards.Output,
	"find":               cards.Output,
	"ls":                 cards.Output,
	"lsp_navigate":       cards.Output,
	"lsp_outline":        cards.Output,
	"lsp_symbols":        cards.Output,
	"ast_grep":           cards.Output,
	"lsp_read_symbol":    symbolBody,
	"lsp_read_enclosing": symbolBody,
	"lsp_diagnostics":    diagnosticsBody,
}
