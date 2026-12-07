package crushcheckpoints

import (
	"fmt"
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

const (
	tokenDim   = "dim"
	tokenOK    = "success"
	tokenTitle = "accent"
	maxCardRow = 8 // files listed in a block before "and n more"
	cardIcon   = "✓"
	cardTitle  = "Checkpoints"
	cardPad    = "  "   // the chat's card column, where tool card headers start
	cardIndent = "    " // a card body's column, two cells in from its header
)

// messageRenderer draws the message that tells the model about an undo, a redo or a restore as a compact block: a
// header like a tool's (a check, the title and what happened), then the files, dim. PiG hands the frontend these rows
// without the message's type, so the extension draws the whole block itself.
func messageRenderer(ctx sdk.Context, message map[string]any, _ sdk.MessageRenderOptions, _ int) ([]string, error) {
	details, _ := message["details"].(map[string]any) //nolint:revive // a message without details shows its content
	if details == nil {
		content, _ := message["content"].(string) //nolint:revive // no content is an empty block

		return strings.Split(content, "\n"), nil
	}

	verb, _ := details["verb"].(string) //nolint:revive // no verb reads as the bare list

	return cardRows(painter(ctx), verb, stringsOf(details["turns"]), stringsOf(details["files"])), nil
}

// cardRows is the block: "✓ Checkpoints Undid #3 label", then one row per file, indented.
func cardRows(paint func(token, text string) string, verb string, turns, files []string) []string {
	what := strings.TrimSpace(verb + " " + strings.Join(turns, "; "))
	rows := []string{"", cardPad + paint(tokenOK, cardIcon) + " " + paint(tokenTitle, pageTitle) + " " + what}

	for i, file := range files {
		if i == maxCardRow {
			rows = append(rows, cardIndent+paint(tokenDim, fmt.Sprintf("and %d more", len(files)-i)))

			break
		}

		rows = append(rows, cardIndent+paint(tokenDim, file))
	}

	return rows
}

// stringsOf is a JSON array of strings, as it arrives from the host.
func stringsOf(v any) []string {
	items, _ := v.([]any) //nolint:revive // anything else is an empty list

	out := make([]string, 0, len(items))

	for _, item := range items {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}

	return out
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
