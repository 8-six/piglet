package crushagents

import (
	"strings"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/subagent"
)

// cardResolver gives crush_agent and crush_agent_status a result renderer: the run's progress while it works, then its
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

			return reportRows(painter(ctx), text), nil
		},
	}
}

const (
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

// reportRows is a finished run's text: the header line the report starts with dim, then the report as the subagent
// wrote it.
func reportRows(paint func(token, text string) string, text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return []string{paint(tokenDim, emptyText)}
	}

	head, body, found := strings.Cut(text, "\n\n")
	if !found || !strings.HasPrefix(head, "Subagent ") {
		return strings.Split(text, "\n")
	}

	bodyRows := strings.Split(body, "\n")
	rows := make([]string, 0, len(bodyRows)+len([]string{head, ""}))
	rows = append(rows, paint(tokenDim, head), "")

	return append(rows, bodyRows...)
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
