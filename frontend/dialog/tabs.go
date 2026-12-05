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
	// OnTabs gives the keys to the tab strip: the open tab is filled and the rows recede with no selected row. Otherwise
	// the open tab is only underlined and the selected row is filled.
	OnTabs bool
	Hints  []Hint
}

// Tabs draws t as Crush's picker dialog with a tab strip under the title. Its list is local: ListHit.Node is "" and
// each row's item id is its index.
func (m *Modal) Tabs(palette style.Palette, id string, t Tabs, columns, rows int) Block {
	ids := make([]string, len(t.Rows))
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}

	strip, spans := tabStrip(palette, t.Names, t.Current, t.OnTabs)
	heading := []string{strip}

	if t.Status != "" {
		heading = append(heading, palette.Fg(style.Warning, " "+t.Status))
	}

	heading = append(heading, "")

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
	}, columns, rows)

	// The strip follows the top border, the title and a blank row, then the filter row and a blank row when there is one.
	block.TabRow = 3
	if t.Title == "" {
		block.TabRow--
	}

	if t.Filter != nil {
		block.TabRow += 2
	}

	for i := range spans {
		spans[i][0]++ // the left border
		spans[i][1]++
	}

	block.Tabs = spans

	return block
}

// tabStrip paints the tab labels, the current one filled while the strip has the keys and underlined otherwise, and
// returns the cell range [from, to) of each inside the dialog's inner width.
func tabStrip(palette style.Palette, names []string, current int, focused bool) (string, [][2]int) {
	var out strings.Builder

	_, _ = out.WriteString(" ")

	column := 1
	spans := make([][2]int, 0, len(names))

	for i, name := range names {
		label := " " + name + " "
		width := ansi.StringWidth(label)

		switch {
		case i == current && focused:
			_, _ = out.WriteString(palette.Fill(style.Primary, style.OnPrimary, label))
		case i == current:
			_, _ = out.WriteString("\x1b[4m" + palette.Fg(style.Primary, label) + "\x1b[24m")
		default:
			_, _ = out.WriteString(palette.Fg(style.FgSubtle, label))
		}

		spans = append(spans, [2]int{column, column + width})
		column += width + 1

		_, _ = out.WriteString(" ")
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
