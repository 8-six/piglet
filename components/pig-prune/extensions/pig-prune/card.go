package pigprune

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-prune/internal/engine"
)

// cardResolver gives compress a result renderer; every other tool keeps what the remaining resolvers choose.
func cardResolver(name string, next func() *sdk.ToolRenderers) *sdk.ToolRenderers {
	if name != engine.CompressTool {
		return next()
	}

	return &sdk.ToolRenderers{
		Shell: sdk.ToolRenderShellSelf,
		Result: func(
			ctx sdk.Context, result sdk.ToolRenderResult, opts sdk.ToolRenderResultOptions,
			render sdk.ToolRenderContext, _ int,
		) ([]string, error) {
			if opts.IsPartial {
				return nil, nil
			}

			text := cards.Text(result)
			if render.IsError {
				return errorRows(text), nil
			}

			summary, _ := render.Args["summary"].(string)

			return cardBody(cards.Painter(ctx), summary, text), nil
		},
	}
}

// cardBody shows the summary kept and the result, dim.
func cardBody(p rowtext.Paint, summary, result string) []string {
	summary, result = strings.TrimSpace(summary), strings.TrimSpace(result)
	if summary == "" {
		if result == "" {
			return []string{p.Do(rowtext.TokenDim, "No output")}
		}

		return strings.Split(result, "\n")
	}

	rows := strings.Split(summary, "\n")
	if result != "" {
		rows = append(rows, p.Do(rowtext.TokenDim, result))
	}

	return rows
}

// errorRows is an error text, one row per line.
func errorRows(text string) []string {
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}
