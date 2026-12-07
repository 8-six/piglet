package crushtodo

import (
	"slices"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
)

// todoBody is the to-do list a todo call sent, completed first, then in progress, then pending, each with its glyph.
func todoBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	items, _ := args["todos"].([]any) //nolint:revive // absent or malformed todos fall back to the output

	type entry struct {
		rank int
		row  string
	}

	var entries []entry

	for _, raw := range items {
		fields, ok := raw.(map[string]any)
		if !ok {
			continue
		}

		label := text(fields["content"])

		switch text(fields["status"]) {
		case "completed":
			entries = append(entries, entry{0, mark(p, rowtext.TokenSuccess, rowtext.GlyphDone, label)})
		case "in_progress":
			if form := text(fields["activeForm"]); form != "" {
				label = form
			}

			entries = append(entries, entry{1, mark(p, rowtext.TokenAccent, rowtext.GlyphCurrent, label)})
		default:
			entries = append(entries, entry{2, mark(p, rowtext.TokenMuted, rowtext.GlyphPending, label)})
		}
	}

	if len(entries) == 0 {
		return cards.Output(p, args, r)
	}

	slices.SortStableFunc(entries, func(a, b entry) int { return a.rank - b.rank })

	rows := make([]string, len(entries))
	for i, e := range entries {
		rows[i] = e.row
	}

	return rows
}

// mark is one to-do row: the glyph in its status colour, then the text.
func mark(p rowtext.Paint, token, glyph, text string) string {
	return p.Do(token, glyph) + " " + p.Do(rowtext.TokenText, text)
}

// text is v as a string, or "" when it is not one.
func text(v any) string {
	s, _ := v.(string) //nolint:revive // anything else reads as empty

	return s
}
