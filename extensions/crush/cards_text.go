package crush

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/8-six/pig-crush/extensions/crush-shared/value"
)

// numbered puts a dim line number before each line, numbering from first.
func numbered(p rowtext.Paint, lines []string, first int) []string {
	width := len(strconv.Itoa(first + len(lines) - 1))
	rows := make([]string, len(lines))

	for i, line := range lines {
		rows[i] = p.Do(rowtext.TokenDim, fmt.Sprintf("%*d", width, first+i)) + "  " + line
	}

	return rows
}

// readBody is a read as numbered lines, from the call's offset. The note read appends after a blank line ("[43 more
// lines in file. ...]") is not a file line and is not numbered.
func readBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	if strings.TrimSpace(r.Text) == "" {
		return cards.Output(p, args, r)
	}

	first := 1
	if offset, ok := args["offset"].(float64); ok && offset > 1 {
		first = int(offset)
	}

	code, note := splitReadNote(r.Text)
	rows := numbered(p, cards.SplitRows(code), first)

	if note != "" {
		rows = append(rows, p.Do(rowtext.TokenDim, note))
	}

	return rows
}

// splitReadNote separates the note read appends after the code, "" when there is none.
func splitReadNote(text string) (code, note string) {
	i := strings.LastIndex(text, "\n\n[")
	if i < 0 || !strings.HasSuffix(strings.TrimRight(text, "\n"), "]") {
		return text, ""
	}

	return text[:i], strings.TrimSpace(text[i+2:])
}

// writeBody is the content the call wrote, numbered.
func writeBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	content := value.As[string](args["content"])
	if content == "" {
		return cards.Output(p, args, r)
	}

	return numbered(p, cards.SplitRows(content), 1)
}

// editBody is PiG's display diff from the result details, added lines green and removed lines red; without one, the
// result text.
func editBody(p rowtext.Paint, args map[string]any, r cards.Result) []string {
	details, _ := r.Details.(map[string]any) //nolint:revive // absent details are fine

	diff := value.As[string](details["diff"])
	if diff == "" {
		return cards.Output(p, args, r)
	}

	rows := cards.SplitRows(diff)

	for i, row := range rows {
		switch {
		case strings.HasPrefix(row, "+"):
			rows[i] = p.Do("toolDiffAdded", row)
		case strings.HasPrefix(row, "-"):
			rows[i] = p.Do("toolDiffRemoved", row)
		default:
			rows[i] = p.Do("toolDiffContext", row)
		}
	}

	return rows
}
