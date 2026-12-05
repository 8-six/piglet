package chat

import "fmt"

const (
	collapsedLines = 10 // Crush's responseContextHeight

	hiddenFormat = "… (%d lines hidden) [click or space to expand]"
)

// collapse keeps the first limit lines of a block that is longer than limit+1; hiding a single line would save no
// room. hidden is how many lines were dropped.
func collapse(lines []string, limit int) (kept []string, hidden int) {
	if len(lines) <= limit+1 {
		return lines, 0
	}

	return lines[:limit], len(lines) - limit
}

// collapseTail is collapse keeping the last limit lines.
func collapseTail(lines []string, limit int) (kept []string, hidden int) {
	if len(lines) <= limit+1 {
		return lines, 0
	}

	return lines[len(lines)-limit:], len(lines) - limit
}

func hiddenHint(hidden int) string {
	return fmt.Sprintf(hiddenFormat, hidden)
}
