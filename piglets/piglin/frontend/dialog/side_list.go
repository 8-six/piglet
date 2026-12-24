package dialog

import (
	"strconv"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// sideList is the names of the tabs in a column left of the rows. A nil list takes no room.
type sideList struct {
	names   []string
	current int
	width   int    // of the names
	hover   string // the tab under the pointer
	offset  int    // the first name in view, set as it draws
	rows    int    // the names in view
}

// sideList is the list of the tabs, nil when they are a strip.
func (t *Tabs) sideList(hover string) *sideList {
	if t.Side == 0 || len(t.Names) == 0 {
		return nil
	}

	return &sideList{names: t.Names, current: t.Current, width: t.Side, hover: hover}
}

// sideChrome is the cells around the names: the padding before them, a blank and the rule after them.
const sideChrome = Side + 2

// cells is the width of the whole column.
func (l *sideList) cells() int {
	if l == nil {
		return 0
	}

	return l.width + sideChrome
}

// beside puts the list left of rows, which are width cells wide.
func (l *sideList) beside(palette style.Palette, rows []string, width int) {
	if l == nil {
		return
	}

	scroll := Scroll{}
	l.offset = scroll.Follow(len(l.names), l.current, len(rows))
	l.rows = min(len(l.names), len(rows))

	bar := style.Scrollbar{Total: len(l.names), View: len(rows), Offset: l.offset}.Cells(palette)

	for i, row := range rows {
		name := ""
		if i < l.rows {
			name = l.name(palette, l.offset+i)
		}

		rule := palette.Fg(style.Border, style.FrameVertical)
		if bar != nil {
			rule = bar[i]
		}

		rows[i] = side + PadTo(name, l.width) + " " + rule + PadTo(row, width)
	}
}

// name draws the name of the tab at that index.
func (l *sideList) name(palette style.Palette, at int) string {
	text := ansi.Truncate(l.names[at], l.width, style.Ellipsis)

	switch {
	case at == l.current:
		return palette.Bold(style.AccentText, text)
	case l.hover == strconv.Itoa(at):
		return palette.Hovered(style.Text, text)
	default:
		return palette.Fg(style.TextMuted, text)
	}
}

// hits are the rows and the cells of the names in a block whose list starts at top; a hidden name has no cells.
func (l *sideList) hits(top int) (rows []int, spans [][2]int) {
	rows, spans = make([]int, len(l.names)), make([][2]int, len(l.names))

	for i := l.offset; i < l.offset+l.rows; i++ {
		rows[i] = top + i - l.offset
		spans[i] = [2]int{1, 1 + l.cells() - 1} // from the border to the rule
	}

	return rows, spans
}
