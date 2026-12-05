package crush

import (
	"slices"
)

// todoBody is the to-do list a todo_write call sent, completed first, then in progress, then pending, each with its
// glyph.
func todoBody(p paint, args map[string]any, r toolResult) []string {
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

		text := str(fields["content"])

		switch str(fields["status"]) {
		case "completed":
			entries = append(entries, entry{0, p.do(tokenSuccess, "✓") + " " + p.do(tokenText, text)})
		case "in_progress":
			if form := str(fields["activeForm"]); form != "" {
				text = form
			}

			entries = append(entries, entry{1, p.do(tokenAccent, "→") + " " + p.do(tokenText, text)})
		default:
			entries = append(entries, entry{2, p.do(tokenMuted, "•") + " " + p.do(tokenText, text)})
		}
	}

	if len(entries) == 0 {
		return outputBody(p, args, r)
	}

	slices.SortStableFunc(entries, func(a, b entry) int { return a.rank - b.rank })

	rows := make([]string, len(entries))
	for i, e := range entries {
		rows[i] = e.row
	}

	return rows
}
