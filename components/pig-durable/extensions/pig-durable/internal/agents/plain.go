package agents

import (
	"regexp"
	"strconv"
	"strings"
)

// A card draws plain rows, so the Markdown marks a model writes are taken off them.
var (
	markdownHeading = regexp.MustCompile(`^\s{0,3}#{1,6}\s+`)
	markdownBold    = regexp.MustCompile(`\*\*([^*\n]+)\*\*|__([^_\n]+)__`)
	markdownCode    = regexp.MustCompile("`([^`\n]+)`")
)

// plainRows is text as rows without heading, bold and inline code marks. A fenced block keeps its lines as they are.
func plainRows(rows []string) []string {
	out := make([]string, 0, len(rows))
	fenced := false

	for _, row := range rows {
		if strings.HasPrefix(strings.TrimSpace(row), "```") {
			fenced = !fenced

			continue
		}

		if !fenced {
			row = markdownHeading.ReplaceAllString(row, "")
			row = markdownBold.ReplaceAllString(row, "$1$2")
			row = markdownCode.ReplaceAllString(row, "$1")
		}

		out = append(out, row)
	}

	return out
}

// took is a run's time as the chat writes durations: "<1s", "12s" or "2m 5s".
func took(seconds int) string {
	const minute = 60

	switch {
	case seconds < 1:
		return "<1s"
	case seconds < minute:
		return strconv.Itoa(seconds) + "s"
	default:
		return strconv.Itoa(seconds/minute) + "m " + strconv.Itoa(seconds%minute) + "s"
	}
}

// listRow is one line of the status list, "- <id> (<mode>) done, 2 turn(s), 0s: <description> transcript: <path>",
// with the ID shortened and the transcript's path, which only the model uses, left out.
func listRow(line string) string {
	line, _, _ = strings.Cut(line, " transcript: ")

	rest, found := strings.CutPrefix(line, "- ")
	if !found {
		return line
	}

	id, tail, found := strings.Cut(rest, " ")
	if !found {
		return line
	}

	tail = strings.Replace(tail, ", 1 turn(s), ", ", 1 turn, ", 1)
	tail = strings.Replace(tail, " turn(s), ", " turns, ", 1)

	return shortID(id) + " " + strings.Replace(tail, ", 0s:", ", <1s:", 1)
}
