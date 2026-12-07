package crushcacheawareprune

import (
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

const tokenDim = "dim"

// cardResolver gives crush_compress a result renderer; every other tool keeps what the remaining resolvers choose. The
// call header is the frontend's.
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

			text := resultText(result)
			if render.IsError {
				return errorRows(text), nil
			}

			summary, _ := render.Args["summary"].(string) //nolint:revive // absent summary shows the result

			return cardBody(painter(ctx), summary, text), nil
		},
	}
}

// cardBody is the summary the model kept in place of the outputs, then the result in dim; without a summary, the
// result.
func cardBody(paint func(token, text string) string, summary, result string) []string {
	summary, result = strings.TrimSpace(summary), strings.TrimSpace(result)
	if summary == "" {
		if result == "" {
			return []string{paint(tokenDim, "No output")}
		}

		return strings.Split(result, "\n")
	}

	rows := strings.Split(summary, "\n")
	if result != "" {
		rows = append(rows, paint(tokenDim, result))
	}

	return rows
}

// errorRows is an error text, one row per line.
func errorRows(text string) []string {
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

func resultText(result sdk.ToolRenderResult) string {
	var texts []string

	for _, block := range result.Content {
		if block["type"] == "text" {
			if text, ok := block["text"].(string); ok {
				texts = append(texts, text)
			}
		}
	}

	return strings.Join(texts, "\n")
}

// painter colours with the active theme; without a UI text stays plain.
func painter(ctx sdk.Context) func(token, text string) string {
	if !ctx.HasUI() {
		return func(_, text string) string { return text }
	}

	theme := ctx.UITheme()

	return func(token, text string) (out string) {
		defer func() {
			if recover() != nil { // an unknown token panics
				out = text
			}
		}()

		return theme.Fg(token, text)
	}
}
