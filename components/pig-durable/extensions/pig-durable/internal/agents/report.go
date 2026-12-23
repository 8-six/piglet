package agents

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/subagent"
)

const (
	reportRowLimit = 8 // of the reply, until the card is expanded
	shortIDRunes   = 4 // of an ID's random part
)

// reportRenderer draws a subagent report as a card.
func reportRenderer(
	ctx sdk.Context, message map[string]any, opts sdk.MessageRenderOptions, width int,
) ([]string, error) {
	details, _ := message["details"].(map[string]any)
	if details == nil { // a report of an earlier version
		content, _ := message["content"].(string)

		return strings.Split(content, "\n"), nil
	}

	return reportCard(cards.Painter(ctx), details, opts, width), nil
}

func reportCard(p rowtext.Paint, details map[string]any, opts sdk.MessageRenderOptions, width int) []string {
	id, _ := details[subagent.DetailID].(string)
	mode, _ := details[subagent.DetailMode].(string)
	status, _ := details[subagent.DetailStatus].(string)
	result, _ := details[subagent.DetailResult].(string)
	failure, _ := details[subagent.DetailError].(string)

	token := rowtext.TokenSuccess
	if status != string(subagent.Done) {
		token = rowtext.TokenError
	}

	turns := number(details[subagent.DetailTurns])
	figures := status + " in " + took(number(details[subagent.DetailSeconds])) + " · " + rowtext.Plural(turns, "turn")
	card := cards.Message{Token: token, Name: "subagent", Target: mode, Detail: shortID(id) + " · " + figures}
	room := cards.MessageWidth(width)

	if failure != "" {
		for _, line := range rowtext.Wrap(failure, room) {
			card.Body = append(card.Body, p.Do(rowtext.TokenError, line))
		}
	}

	limit := reportRowLimit
	if opts.Expanded {
		limit = 0
	}

	card.Body = append(card.Body, replyRows(p, result, limit, room)...)

	return card.Rows(p, width)
}

// replyRows is the run's reply, wrapped to room cells and cut to limit rows; 0 keeps them all.
func replyRows(p rowtext.Paint, result string, limit, room int) []string {
	result = strings.TrimSpace(result)
	if result == "" {
		return []string{p.Do(rowtext.TokenDim, emptyText)}
	}

	var rows []string

	for _, line := range plainRows(cards.SplitRows(result)) {
		for _, part := range rowtext.Wrap(line, room) {
			rows = append(rows, p.Do(rowtext.TokenMuted, part))
		}
	}

	if hidden := len(rows) - limit; limit > 0 && hidden > 0 {
		more := rowtext.GlyphEllipsis + " " + rowtext.Plural(hidden, "more line")
		rows = append(rows[:limit], p.Do(rowtext.TokenDim, more))
	}

	return rows
}

// shortID is enough of a run's ID to tell runs apart, such as "explore-MQM3…-1", as the tool cards cut it.
func shortID(id string) string {
	mode, rest, found := strings.Cut(id, "-")
	last := strings.LastIndex(rest, "-")

	if !found || last <= shortIDRunes {
		return id
	}

	return mode + "-" + rest[:shortIDRunes] + rowtext.GlyphEllipsis + rest[last:]
}

// number reads a count from details, which arrive as a float64 after the host's JSON round trip.
func number(v any) int {
	switch n := v.(type) {
	case float64:
		return int(n)
	case int:
		return n
	default:
		return 0
	}
}
