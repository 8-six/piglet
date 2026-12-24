package pigquestion

import (
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"
)

// tabLine draws one tab per question and Submit, marking answered ones.
func (m *model) tabLine(p paint, width int) (string, [][2]int) { //nolint:funlen,gocognit
	names := m.tabNames()
	spans := make([][2]int, len(names))

	if len(names) == 0 || width <= 0 {
		return "", spans
	}

	current := min(max(m.tab, 0), len(names)-1)
	start, end := tabWindow(names, width, current)

	var out strings.Builder

	column := 0
	write := func(text string) {
		_, _ = out.WriteString(text) // writes to a [strings.Builder] cannot fail
		column += tui.VisibleWidth(text)
	}

	control := func(label string, index int) {
		if column+2 > width {
			return
		}

		begin := column

		write(p.fg(tokenDim, label))

		spans[index] = [2]int{begin, column}

		write(" ")
	}

	if start > 0 {
		control("‹", start-1)
	}

	for i := start; i < end; i++ {
		reserve := 0
		if end < len(names) {
			reserve = 2
		}

		name := names[i]
		if i < len(m.questions) && m.answered(i) {
			name = icon.Done.Lead() + name
		}

		// The label carries no padding of its own, so the first tab's text lines up with the title and the question.
		label := tui.TruncateToWidth(name, max(0, width-column-reserve), rowtext.GlyphEllipsis, false)
		if i == current {
			label = p.bold(tokenAccent, label)
		} else {
			label = p.fg(tokenMuted, label)
		}

		begin := column

		write(label)

		spans[i] = [2]int{begin, column}

		if column < width-reserve {
			write(tabGap)
		}
	}

	if end < len(names) {
		control("›", end)
	}

	return out.String(), spans
}

// tabGap is the blank run between two tabs; tabWindow's cost counts it.
const tabGap = "   "

// tabNames are the tab labels of the ask dialog: the question headers, then Submit when there is more than one.
func (m *model) tabNames() []string {
	if len(m.questions) == 1 {
		return []string{m.questions[0].Header}
	}

	names := make([]string, 0, len(m.questions)+1)
	for _, q := range m.questions {
		names = append(names, q.Header)
	}

	return append(names, "Submit")
}

// tabWindow is the range of tabs shown around current.
func tabWindow(names []string, width, current int) (start, end int) {
	start, end = current, current+1

	cost := func(a, b int) int {
		n := 1
		if a > 0 {
			n += 2
		}

		if b < len(names) {
			n += 2
		}

		for i := a; i < b; i++ {
			n += tui.VisibleWidth(names[i]) + len("   ")
		}

		return n
	}

	for {
		if start > 0 && cost(start-1, end) <= width {
			start--

			continue
		}

		if end < len(names) && cost(start, end+1) <= width {
			end++

			continue
		}

		break
	}

	return start, end
}

// tabTrack is the row under the tabs: a track, with the open tab's part of it in the accent.
func tabTrack(p paint, open [2]int, width int) string {
	return p.fg(tokenBorder, strings.Repeat(rowtext.GlyphRule, open[0])) +
		p.fg(tokenAccent, strings.Repeat(rowtext.GlyphOpenTab, open[1]-open[0])) +
		p.fg(tokenBorder, strings.Repeat(rowtext.GlyphRule, max(0, width-open[1])))
}
