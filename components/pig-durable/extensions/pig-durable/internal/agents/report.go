package agents

import (
	"strconv"
	"strings"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

const (
	cardPad    = "  "   // the chat's card column, where tool card headers start
	cardIndent = "    " // a card body's column, two cells in from its header

	reportRowLimit = 8 // of the reply, until the card is expanded
	shortIDRunes   = 4 // of an ID's random part
)

// reportRenderer draws a subagent's report as a card: how the run ended in the header, then its reply. The framing the
// model reads around the reply, and how to call the run back, stay out of the card.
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

	icon, token := rowtext.GlyphDone, rowtext.TokenSuccess
	if status != string(subagent.Done) {
		icon, token = rowtext.GlyphError, rowtext.TokenError
	}

	turns := number(details[subagent.DetailTurns])
	seconds := strconv.Itoa(number(details[subagent.DetailSeconds]))
	figures := status + " in " + seconds + "s · " + rowtext.Plural(turns, "turn")
	head := cardPad + p.Do(token, icon) + " " + p.Do(rowtext.TokenAccent, "Subagent") + " " + mode + "  " +
		p.Do(rowtext.TokenDim, shortID(id)+" · "+figures)
	rows := []string{head}
	room := width - len(cardIndent) - len(cardPad)

	if failure != "" {
		for _, line := range rowtext.Wrap(failure, room) {
			rows = append(rows, cardIndent+p.Do(rowtext.TokenError, line))
		}
	}

	limit := reportRowLimit
	if opts.Expanded {
		limit = 0
	}

	return append(rows, replyRows(p, result, limit, room)...)
}

// replyRows is the run's reply, wrapped to room cells and cut to limit rows; 0 keeps them all.
func replyRows(p rowtext.Paint, result string, limit, room int) []string {
	result = strings.TrimSpace(result)
	if result == "" {
		return []string{cardIndent + p.Do(rowtext.TokenDim, emptyText)}
	}

	var rows []string

	for _, line := range cards.SplitRows(result) {
		for _, part := range rowtext.Wrap(line, room) {
			rows = append(rows, cardIndent+p.Do(rowtext.TokenMuted, part))
		}
	}

	if hidden := len(rows) - limit; limit > 0 && hidden > 0 {
		more := rowtext.GlyphEllipsis + " " + rowtext.Plural(hidden, "more line")
		rows = append(rows[:limit], cardIndent+p.Do(rowtext.TokenDim, more))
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
