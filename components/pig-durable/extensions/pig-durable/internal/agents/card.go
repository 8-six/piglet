package agents

import (
	"regexp"
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/subagent"
)

// cardResolver renders the run and status actions. Other tools use the next resolver.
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
			text := cards.Text(result)
			if render.IsError {
				return strings.Split(strings.TrimRight(text, "\n"), "\n"), nil
			}

			if opts.IsPartial {
				return progressRows(cards.Painter(ctx), text), nil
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

			return reportRows(cards.Painter(ctx), text), nil
		},
	}
}

const (
	actionStatus = "status"
	emptyText    = "No reply"
)

// progressRows is a streamed progress text: the state line in the accent colour, the running tool dim.
func progressRows(p rowtext.Paint, text string) []string {
	rows := strings.Split(strings.TrimSpace(text), "\n")

	for i, row := range rows {
		if i == 0 {
			rows[i] = p.Do(rowtext.TokenAccent, row)
		} else {
			rows[i] = p.Do(rowtext.TokenDim, row)
		}
	}

	return rows
}

// reportRows is a finished run's card: a dim header line, then the reply.
func reportRows(p rowtext.Paint, text string) []string {
	text = strings.TrimSpace(text)
	if text == "" {
		return []string{p.Do(rowtext.TokenDim, emptyText)}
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
	rows := make([]string, 0, len(bodyRows)+1)
	rows = append(rows, p.Do(rowtext.TokenDim, headRow(head)))

	return append(rows, bodyRows...)
}

// reportHead is a report's first line: "Subagent <id> (<mode>) done after 3s, 1 turn(s).".
var reportHead = regexp.MustCompile(`^Subagent (\S+) \([^)]*\) (.+) after (\S+), (\d+) turn\(s\)\.$`)

// headRow shortens a report's first line for the card, whose header has the mode: "<id> · done in 3s · 1 turn".
func headRow(head string) string {
	m := reportHead.FindStringSubmatch(head)
	if m == nil {
		return head
	}

	took := m[3]
	if took == "0s" {
		took = "<1s"
	}

	turns, _ := strconv.Atoi(m[4]) // digits only

	return shortID(m[1]) + " · " + m[2] + " in " + took + " · " + rowtext.Plural(turns, "turn")
}
