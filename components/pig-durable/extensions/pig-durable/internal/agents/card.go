package agents

import (
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

// cardResolver gives the run and status actions a result renderer: the run's progress while it works, then its
// report. Every other tool keeps what the remaining resolvers choose. The call header is the frontend's.
func cardResolver(name string, next func() *sdk.ToolRenderers) *sdk.ToolRenderers {
	if name != subagent.ToolAgent && name != subagent.ToolResult && name != subagent.ToolSteer &&
		name != subagent.ToolStop && name != "crush_agent" {
		return next()
	}

	return &sdk.ToolRenderers{
		Shell: sdk.ToolRenderShellSelf,
		Result: func(
			ctx sdk.Context, result sdk.ToolRenderResult, opts sdk.ToolRenderResultOptions,
			render sdk.ToolRenderContext, _ int,
		) ([]string, error) {
			text := resultText(result)
			if render.IsError {
				return strings.Split(strings.TrimRight(text, "\n"), "\n"), nil
			}

			if opts.IsPartial {
				return progressRows(painter(ctx), text), nil
			}

			if action, _ := render.Args["action"].(string); action == actionStatus && strings.HasPrefix(text, "- ") {
				rows := strings.Split(strings.TrimSpace(text), "\n")
				for i, row := range rows {
					rows[i] = listRow(row)
				}

				return rows, nil
			}

			if id, _ := render.Args["id"].(string); id != "" { // the header already shows the ID cut short
				text = strings.ReplaceAll(text, id, shortID(id))
			}

			return reportRows(painter(ctx), text), nil
		},
	}
}

const (
	actionStatus = "status"

	tokenDim    = "dim"
	tokenAccent = "accent"
	emptyText   = "No reply"
)

// progressRows is a streamed progress text: the state line in the accent colour, the running tool dim.
func progressRows(paint func(token, text string) string, text string) []string {
	rows := strings.Split(strings.TrimSpace(text), "\n")

	for i, row := range rows {
		if i == 0 {
			rows[i] = paint(tokenAccent, row)
		} else {
			rows[i] = paint(tokenDim, row)
		}
	}

	return rows
}

// reportRows is a finished run's text: the header line the report starts with dim, then the reply as the subagent
// wrote it. The framing the model reads around the reply stays out of the card.
func reportRows(paint func(token, text string) string, text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return []string{paint(tokenDim, emptyText)}
	}

	head, rest, found := strings.Cut(text, "\n\n")
	if !found || !strings.HasPrefix(head, "Subagent ") {
		return strings.Split(text, "\n")
	}

	_, framed, found := strings.Cut(rest, subagent.OutputOpen+"\n")
	if found {
		rest, _, _ = strings.Cut(framed, "\n"+subagent.OutputClose)
	}

	bodyRows := plainRows(strings.Split(rest, "\n"))
	rows := make([]string, 0, len(bodyRows)+len([]string{head, ""}))
	rows = append(rows, paint(tokenDim, headRow(head)), "")

	return append(rows, bodyRows...)
}

// headRow shortens a report's first line, "Subagent <id> (<mode>) done after 3s, 1 turn(s).", for the card.
func headRow(head string) string {
	words := strings.SplitN(head, " ", len([]string{"Subagent", "id", "rest"}))
	if len(words) < len([]string{"Subagent", "id", "rest"}) {
		return head
	}

	rest := strings.Replace(words[2], "1 turn(s).", "1 turn", 1)
	rest = strings.Replace(rest, " after 0s,", " after <1s,", 1)

	return words[0] + " " + shortID(words[1]) + " " + strings.Replace(rest, "turn(s).", "turns", 1)
}

func resultText(result sdk.ToolRenderResult) string {
	texts := make([]string, 0, len(result.Content))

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
