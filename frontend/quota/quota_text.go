package quota

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func creditText(c *Credits) string {
	switch {
	case c.Unlimited:
		return "unlimited"
	case c.Balance != "" && c.Has:
		return c.Balance
	case c.Balance != "":
		return c.Balance + " (none left)"
	case c.Has:
		return "available"
	default:
		return "none"
	}
}

func spendText(s *Spend) string {
	money := func(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) + " " + s.Currency }

	var text string

	switch {
	case s.Used != nil && s.Limit != nil:
		text = money(*s.Used) + " of " + money(*s.Limit)
	case s.Used != nil:
		text = money(*s.Used)
	case s.Limit != nil:
		text = "limit " + money(*s.Limit)
	default:
		text = "no limit set"
	}

	if s.Period != "" {
		text += " per " + s.Period
	}

	return strings.TrimSpace(text)
}

func formatValue(v float64, unit string) string {
	text := strconv.FormatFloat(v, 'f', -1, 64)
	if v >= 1000 { //nolint:mnd // the compact form starts at a thousand
		text = style.Compact(int(v))
	}

	return strings.TrimSpace(text + " " + unit)
}

// pad cuts s to width cells or pads it with spaces.
func pad(s string, width int) string {
	s = ansi.Truncate(s, width, style.Ellipsis)

	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

const focusMarkWidth = 2 // the focus glyph and a space, or two spaces
