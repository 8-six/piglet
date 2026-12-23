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
	// Tallest is the rows of the longest tab, so the dialog keeps its height from tab to tab.
	Tallest int
}

// TabStrip is the tab component. It returns the line and each tab's cells.
func TabStrip( //nolint:cyclop,funlen,gocognit // window selection and painting must share the same cell positions
	palette style.Palette, names []string, current int, done map[int]bool, _ bool, width int, hover string,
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
	write(" ")

	control := func(label string, index int) {
		if column+2 > width {
			return
		}

		begin := column

		text := label
		if hover == strconv.Itoa(index) {
			text = palette.FgHover(style.FgSubtle, text)
		} else {
			text = palette.Fg(style.FgSubtle, text)
		}

		write(text)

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
			word := strings.TrimSpace(label)
			lead, tail, _ := strings.Cut(label, word)
			label = lead + style.Underline(palette.Bold(style.Accent, word)) + tail
		case hover == strconv.Itoa(i):
			label = palette.FgHover(style.Text, label)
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

// DescriptionLines is the least height of a settings description area.
const DescriptionLines = 3

// descriptionBox is the description under a settings list, wrapped whole under a rule.
func descriptionBox(palette style.Palette, text string, width int, token style.Token) []string {
	inner := max(width-padCells, 1)
	rows := wrapDescription(palette, token, text, inner)

	out := make([]string, 0, DescriptionLines+1)
	out = append(out, " "+palette.Fg(style.Separator, strings.Repeat(style.SectionSeparator, max(width-padCells, 0))))

	for i := range max(DescriptionLines, len(rows)) {
		line := ""
		if i < len(rows) {
			line = rows[i]
		}

		out = append(out, " "+PadTo(line, inner))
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
