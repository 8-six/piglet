package frontend

import (
	"slices"
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/style"
)

// dockWindow cuts a docked component's block to height rows: it keeps the borders, scrolls the rows between them to the
// one with the cursor, and counts the hidden ones on the last row.
func (s *session) dockWindow(block dialog.Block, height int) dialog.Block {
	const around = 3 // the borders and the blank row over the bottom one

	hidden := len(block.Lines) - height
	if hidden <= 0 || height <= around {
		block.Lines = block.Lines[:max(0, min(len(block.Lines), height))]
		s.dockTop = 0

		return block
	}

	rows := block.Lines[1 : len(block.Lines)-2]
	room := height - around

	top := 0
	if at := slices.IndexFunc(rows, hasCursor); at >= room-1 {
		top = at - room/2 //nolint:mnd // the middle, so the row's description shows too
	}

	top = min(max(0, top), hidden)
	s.dockTop = min(max(-top, s.dockTop), hidden-top)
	top += s.dockTop

	source := block.Source
	if source == nil {
		source = make([]int, len(rows))
		for i := range source {
			source[i] = i
		}
	}

	lines := make([]string, 0, height)
	lines = append(lines, block.Lines[0])
	lines = append(lines, rows[top:top+room]...)
	lines = append(lines, s.hiddenRow(top, hidden-top, ansi.StringWidth(block.Lines[0])), block.Lines[len(block.Lines)-1])
	block.Lines, block.Source = lines, source[min(top, len(source)):]

	return block
}

// hasCursor reports a framed row whose text starts with the list cursor.
func hasCursor(row string) bool {
	text := strings.TrimPrefix(ansi.Strip(row), style.FrameVertical)

	return strings.HasPrefix(text, " "+icon.Cursor.String()) || strings.HasPrefix(text, " "+style.PiCursor)
}

// hiddenRow is a framed row that counts the rows over and under a window.
func (s *session) hiddenRow(above, below, width int) string {
	var counts []string

	if above > 0 {
		counts = append(counts, style.ArrowUp+" "+strconv.Itoa(above)+" more")
	}

	if below > 0 {
		counts = append(counts, style.ArrowDown+" "+strconv.Itoa(below)+" more")
	}

	edge := s.palette.Fg(style.Separator, style.FrameVertical)
	text := " " + s.palette.Fg(style.FgMoreSubtle, strings.Join(counts, "  "))

	return edge + dialog.PadTo(text, max(0, width-dialog.BorderCells)) + edge
}

// dockKey scrolls a docked component that does not fit with pgup and pgdn; every other key is the component's.
func (s *session) dockKey(input string) bool {
	k, ok := keys.Parse(input)
	if !ok || k.Release {
		return false
	}

	step := max(1, s.dockArea.H/2) //nolint:mnd // half a page keeps rows in view

	switch k.Name { //nolint:exhaustive // the other keys are the component's
	case keys.PageUp:
		s.dockTop -= step
	case keys.PageDown:
		s.dockTop += step
	default:
		s.dockTop = 0

		return false
	}

	_ = s.paint() // a failed repaint is retried by the next one

	return true
}
