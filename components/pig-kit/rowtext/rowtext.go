// Package rowtext lays out report rows as plain text with theme colors.
package rowtext

import (
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/8-six/piglin/extensions/pig-kit/termtext"
)

const (
	thousand    = 1_000
	million     = 1_000_000
	hoursInDay  = 24
	hoursInWeek = 7 * hoursInDay
)

// Count is a token count in Crush's short form, with a lowercase k: 950, 12.4k, 1.2M.
func Count(n int) string {
	switch {
	case n >= million:
		return shortCount(float64(n)/million) + "M"
	case n >= thousand:
		return shortCount(float64(n)/thousand) + "k"
	default:
		return strconv.Itoa(n)
	}
}

func shortCount(v float64) string {
	return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0")
}

// Until is how long from now to a Unix-seconds time: "now", "4h", "5d".
func Until(now time.Time, unix int64) string {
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

// Age is how long ago t was, in Crush's short form: "now", "5m", "3h", "2d", "4w".
func Age(now, t time.Time) string {
	d := now.Sub(t)

	switch {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < hoursInDay*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 2*hoursInWeek*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/hoursInDay))
	default:
		return fmt.Sprintf("%dw", int(d.Hours()/hoursInWeek))
	}
}

// Plural is n and word, with an s after the word unless n is one.
func Plural(n int, word string) string {
	if n == 1 {
		return "1 " + word
	}

	return fmt.Sprintf("%d %ss", n, word)
}

// Typography that is the same in every icon set. What a set changes is in the icon package.
const (
	GlyphSeparator = "·"   // between parts of one line
	GlyphBullet    = "•"   // between footer hints
	GlyphRule      = "─"   // a section rule
	GlyphEllipsis  = "…"   // text cut short
	GlyphTimes     = "×"   // a multiplication in the cost report
	GlyphDiagonal  = "╱"   // a dialog title's fill
	GlyphThumb     = "┃"   // where a list that scrolls is
	GlyphRail      = "│"   // the left edge of a card
	GlyphTicked    = "[x]" // an option that is chosen, one of several that can be
	GlyphUnticked  = "[ ]" // an option that is not
)

// Paint colours text with a theme token; the nil Paint leaves text plain, as when there is no UI to draw on.
type Paint func(token, text string) string

// Do colours text with token, or returns it as it is for a nil Paint.
func (p Paint) Do(token, text string) string {
	if p == nil {
		return text
	}

	return p(token, text)
}

// Strong is Do in bold, plain for a nil Paint.
func (p Paint) Strong(token, text string) string {
	if p == nil {
		return text
	}

	return "\x1b[1m" + p(token, text) + "\x1b[22m"
}

// Theme tokens of PiG's theme the screens paint with.
const (
	TokenMuted   = "muted"
	TokenDim     = "dim"
	TokenText    = "text"
	TokenAccent  = "accent"
	TokenSuccess = "success"
	TokenBorder  = "borderMuted"
	TokenError   = "error"
	TokenWarning = "warning"
)

// Heading is a label followed by a rule that fills the rest of width.
func Heading(p Paint, label string, width int) string {
	rule := strings.Repeat(GlyphRule, max(width-utf8.RuneCountInString(label)-1, 0))

	return p.Do(TokenDim, label) + " " + p.Do(TokenBorder, rule)
}

// Pair puts left and right on one row, right-aligned in width; at least one space separates them. A left that does not
// fit is cut, and loses its colours with it.
func Pair(left, right string, width int) string {
	if room := width - Visible(right) - 1; Visible(left) > room {
		left = Cut(termtext.Plain(left), max(room, 0))
	}

	gap := width - Visible(left) - Visible(right)

	return left + strings.Repeat(" ", max(gap, 1)) + right
}

// Visible is the cell count of s without its colour codes.
func Visible(s string) int {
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

// Wrap breaks line at spaces into rows of at most width cells; a longer word is cut. An empty line is one empty row.
func Wrap(line string, width int) []string {
	width = max(width, 1)

	var rows []string

	current := ""

	for word := range strings.FieldsSeq(line) {
		if utf8.RuneCountInString(word) > width && current != "" {
			rows, current = append(rows, current), ""
		}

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

// Cut shortens text to width runes, ending in an ellipsis when it was cut.
func Cut(text string, width int) string {
	r := []rune(text)
	if len(r) <= width {
		return text
	}

	return string(r[:max(width-1, 0)]) + GlyphEllipsis
}
