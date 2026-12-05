package crush

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

// heading is a label followed by a rule up to width.
func heading(p paint, label string, width int) string {
	rule := strings.Repeat("─", max(width-utf8.RuneCountInString(label)-1, 0))

	return p.do(tokenDim, label) + " " + p.do(tokenBorder, rule)
}

// pair puts left and right on one row, right-aligned in width.
func pair(left, right string, width int) string {
	gap := width - visible(left) - visible(right)

	return left + strings.Repeat(" ", max(gap, 1)) + right
}

// visible is the cell count of s without its colour codes.
func visible(s string) int {
	n, inEscape := 0, false

	for _, r := range s {
		switch {
		case r == '\x1b':
			inEscape = true
		case inEscape:
			inEscape = r != 'm'
		default:
			n++
		}
	}

	return n
}

// wrap breaks line at spaces into rows of at most width cells; a longer word is cut.
func wrap(line string, width int) []string {
	width = max(width, 1)

	var rows []string

	current := ""

	for word := range strings.FieldsSeq(line) {
		for utf8.RuneCountInString(word) > width {
			cut := []rune(word)
			rows, word = append(rows, string(cut[:width])), string(cut[width:])
		}

		switch {
		case current == "":
			current = word
		case utf8.RuneCountInString(current)+1+utf8.RuneCountInString(word) <= width:
			current += " " + word
		default:
			rows, current = append(rows, current), word
		}
	}

	if current != "" || len(rows) == 0 {
		rows = append(rows, current)
	}

	return rows
}

// count is a token count in Crush's short form: 950, 12.4K, 1.2M.
func count(n int) string {
	switch {
	case n >= million:
		return fmt.Sprintf("%.1fM", float64(n)/million)
	case n >= thousand:
		return fmt.Sprintf("%.1fK", float64(n)/thousand)
	default:
		return strconv.Itoa(n)
	}
}

// until is how long from now to a Unix-seconds time: "now", "4h", "5d".
func until(now time.Time, unix int64) string {
	d := time.Unix(unix, 0).Sub(now)

	switch {
	case d <= 0:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes())+1)
	case d < hoursInDay*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	}

	return fmt.Sprintf("%dd", int(d.Hours()/hoursInDay))
}

func plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}

	return fmt.Sprintf("%d %ss", n, word)
}
