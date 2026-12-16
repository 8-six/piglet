package dialog

import (
	"slices"
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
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
	// OnTabs gives the keys to the tab strip: the open tab is filled and the rows recede with no selected row.
	// Otherwise the open tab is only underlined and the selected row is filled.
	OnTabs bool
	Hints  []Hint
}

// Tabs draws t as Crush's picker dialog with a tab strip under the title, centred in area. Its list is local:
// ListHit.Node is "" and each row's item id is its index.
func (m *Modal) Tabs(palette style.Palette, id string, t Tabs, area Area) Block {
	ids := make([]string, len(t.Rows))
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}

	width := max(0, min(MaxWidth, area.W)-BorderCells)
	strip, spans := tabStripWindow(palette, t.Names, t.Current, t.OnTabs, width, m.TabHover)
	heading := []string{strip}

	var below []string

	switch {
	case t.Status != "":
		below = noteLines(palette, style.Warning, t.Status, width)
	case t.Note != "":
		below = noteLines(palette, style.FgMostSubtle, t.Note, width)
	default:
	}

	query := ""
	m.Query = t.Filter

	if t.Filter != nil {
		query = t.Filter.Text
	}

	block := m.picker(palette, id, picker{
		ids:        ids,
		title:      t.Title,
		heading:    heading,
		searchable: t.Filter != nil,
		query:      query,
		rows:       t.Rows,
		selected:   t.Selected,
		hints:      t.Hints,
		dim:        t.OnTabs,
		settings:   true,
		below:      below,
	}, area)

	// The strip follows the top border, the title and a blank row, then the filter row and a blank row when there is
	// one.
	block.TabRow = FrameTop
	if t.Title == "" {
		block.TabRow--
	}

	if t.Filter != nil {
		block.TabRow += 2
	}

	for i := range spans {
		if spans[i][1] > spans[i][0] {
			spans[i][0]++ // the left border
			spans[i][1]++
		}
	}

	block.Tabs = spans

	return block
}

// tabStripWindow keeps complete labels around the active tab and returns their painted cell spans.
//
//nolint:cyclop,funlen,gocognit // window selection and painting must share the same cell positions
func tabStripWindow(
	palette style.Palette, names []string, current int, focused bool, width int, hover string,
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
	// Writes to a [strings.Builder] cannot fail.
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
		label := ansi.Truncate(" "+names[i]+" ", available, style.Ellipsis)
		begin := column

		switch {
		case i == current && focused:
			label = palette.Fill(style.Primary, style.OnPrimary, label)
		case i == current:
			label = "\x1b[4m" + palette.Fg(style.Primary, label) + "\x1b[24m"
		case hover == strconv.Itoa(i):
			label = palette.FgHover(style.FgSubtle, label)
		default:
			label = palette.Fg(style.FgSubtle, label)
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

// TabAt is the index of the tab label at the cell (row, column) of the block, or -1.
func (b Block) TabAt(row, column int) int {
	if len(b.Tabs) == 0 || row != b.TabRow {
		return -1
	}

	return slices.IndexFunc(b.Tabs, func(span [2]int) bool { return column >= span[0] && column < span[1] })
}

// noteLines wraps a status or help line to width cells, one cell in from the border on every row.
func noteLines(palette style.Palette, token style.Token, text string, width int) []string {
	rows := Wrap(palette, token, text, max(width-1, 1))

	for i := range rows {
		rows[i] = " " + rows[i]
	}

	return rows
}
