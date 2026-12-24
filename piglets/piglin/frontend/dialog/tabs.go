package dialog

import (
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
	"github.com/8-six/piglin/frontend/truncate"
)

// Tabs is a dialog of tabs over a list the frontend owns.
type Tabs struct {
	Title    string
	Names    []string
	Current  int
	Rows     []Row
	Selected int
	// Filter is the filter row, nil for none.
	Filter *Input
	Status string // a line under the tabs, such as a validation error; "" for none
	// Note is a dim line under the tabs while there is no Status, such as the help of the picked row; "" for none.
	Note string
	// OnTabs gives the keys to the tab strip: the open tab is focused and the rows recede with no selected row.
	OnTabs bool
	// Done marks tabs already completed, such as answered ask questions; they carry a ✓ prefix.
	Done  map[int]bool
	Hints []Hint
	// Side is the width of the names in a list left of the rows, 0 for a strip over them.
	Side int
	// Tallest is the rows of the longest tab, so the dialog keeps its height from tab to tab.
	Tallest int
	// Most is the widest the dialog gets, 0 for the width dialogs share.
	Most int
}

// TabStrip is the tab component. It returns the line and each tab's cells. While the keys are on it,
// focused, it has the focus bar.
//
//nolint:cyclop,funlen,gocognit,revive // window selection and painting must share the same cell positions
func TabStrip(
	palette style.Palette, names []string, current int, done map[int]bool, focused bool, width int, hover string,
) (string, [][2]int) {
	spans := make([][2]int, len(names))
	if len(names) == 0 || width <= 0 {
		return "", spans
	}

	current = min(max(current, 0), len(names)-1)
	start, end := current, current+1

	cost := func(a, b int) int {
		n := 1
		if a > 0 {
			n += 2
		}

		if b < len(names) {
			n += 2
		}

		for i := a; i < b; i++ {
			n += ansi.StringWidth(names[i]) + len("   ")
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

	var out strings.Builder

	column := 0
	write := func(text string) { _, _ = out.WriteString(text); column += ansi.StringWidth(text) }

	if focused {
		write(palette.Fg(style.Accent, icon.Cursor.String()))
	} else {
		write(" ")
	}

	control := func(label string, index int) {
		if column+2 > width {
			return
		}

		begin := column

		if hover == strconv.Itoa(index) {
			write(palette.Hovered(style.TextMuted, label))
		} else {
			write(palette.Fg(style.TextMuted, label))
		}

		spans[index] = [2]int{begin, column}

		write(" ")
	}
	if start > 0 {
		control(style.PreviousMarker, start-1)
	}

	for i := start; i < end; i++ {
		reserve := 0
		if end < len(names) {
			reserve = 2
		}

		available := max(0, width-column-reserve)
		text := " " + names[i] + " "

		if done[i] {
			text = " " + icon.Done.Lead() + names[i] + " "
		}

		label := ansi.Truncate(text, available, style.Ellipsis)
		begin := column

		switch {
		case i == current:
			label = palette.Bold(style.AccentText, label)
		case hover == strconv.Itoa(i):
			label = palette.Hovered(style.Text, label)
		default:
			label = palette.Fg(style.TextMuted, label)
		}

		write(label)

		spans[i] = [2]int{begin, column}
		if column < width-reserve {
			write(" ")
		}
	}

	if end < len(names) {
		control(style.FocusMarker, end)
	}

	return out.String(), spans
}

// TabTrack is the row under a [TabStrip]: a track, with the open tab's part of it in the accent.
func TabTrack(palette style.Palette, open [2]int, width int) string {
	line := func(token style.Token, glyph string, cells int) string {
		return palette.Fg(token, strings.Repeat(glyph, max(0, cells)))
	}

	from, to := open[0]+1, open[1]-1 // the label without its blanks

	return "  " + line(style.Border, style.SectionSeparator, from-Side) +
		line(style.Accent, style.TabUnderline, to-from) + line(style.Border, style.SectionSeparator, width-Side-to)
}

// DescriptionLines is the least height of a settings description area.
const DescriptionLines = 3

// descriptionBox is the description under a settings list, wrapped whole after a blank row.
func descriptionBox(palette style.Palette, text string, width int, token style.Token) []string {
	inner := max(width-padCells, 1)
	rows := wrapDescription(palette, token, text, inner)

	out := make([]string, 0, DescriptionLines+1)
	out = append(out, "")

	for i := range max(DescriptionLines, len(rows)) {
		line := ""
		if i < len(rows) {
			line = rows[i]
		}

		out = append(out, side+PadTo(line, inner))
	}

	return out
}

// wrapDescription wraps text, truncating long paths in the middle.
//
//nolint:gocognit // word wrapping, path truncation and line flushing in one small helper
func wrapDescription(palette style.Palette, token style.Token, text string, width int) []string {
	var out []string

	for paragraph := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
		current := ""

		flush := func() {
			if current != "" {
				out = append(out, palette.Fg(token, current))
				current = ""
			}
		}

		for word := range strings.FieldsSeq(paragraph) {
			if ansi.StringWidth(word) > width {
				if strings.ContainsAny(word, `/\\`) {
					word = truncate.Path(word, width)
				} else {
					word = truncate.End(word, width)
				}
			}

			if current == "" {
				current = word

				continue
			}

			if ansi.StringWidth(current)+1+ansi.StringWidth(word) <= width {
				current += " " + word
			} else {
				flush()

				current = word
			}
		}

		flush()
	}

	return out
}
