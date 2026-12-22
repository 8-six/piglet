package background

import (
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/jobs"
)

// cardResolver draws the result of a background bash call, or of a job start, as a short card; any other call keeps the
// built-in bash card.
func cardResolver(_ *jobs.Registry) sdk.ToolRendererResolver {
	return func(name string, next func() *sdk.ToolRenderers) *sdk.ToolRenderers {
		if name != bashName {
			return next()
		}

		previous := next()

		return &sdk.ToolRenderers{Result: func(
			ctx sdk.Context, result sdk.ToolRenderResult, opts sdk.ToolRenderResultOptions,
			render sdk.ToolRenderContext, width int,
		) ([]string, error) {
			joined := cardText(result)

			background, ok := render.Args["background"].(bool)

			background = ok && background
			if !background && !strings.HasPrefix(joined, "Started background job ") {
				if previous != nil && previous.Result != nil {
					return previous.Result(ctx, result, opts, render, width)
				}

				return strings.Split(joined, "\n"), nil
			}

			return cardRows(joined), nil
		}}
	}
}

// cardRows is the card body: the first row and the last three when there are more than five, so a long log stays short.
func cardRows(text string) []string {
	rows := strings.Split(strings.TrimSpace(text), "\n")

	const maxRows = 5

	if len(rows) > maxRows {
		rows = append([]string{rows[0], glyphEllipsis}, rows[len(rows)-3:]...)
	}

	return rows
}

// cardText is the text blocks of a result joined by newlines.
func cardText(result sdk.ToolRenderResult) string {
	var text []string

	for _, block := range result.Content {
		if block["type"] == "text" {
			if value, ok := block["text"].(string); ok {
				text = append(text, value)
			}
		}
	}

	return strings.Join(text, "\n")
}

const (
	cardPad    = "  "   // the chat's card column, where tool card headers start
	cardIndent = "    " // a card body's column, two cells in from its header
)
