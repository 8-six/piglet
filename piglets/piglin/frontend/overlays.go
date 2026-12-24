package frontend

import (
	"slices"
	"strconv"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/style"
)

// pruneAging reports whether the open Context overlay shows a cache age that moves with the clock.
func (s *session) pruneAging() bool {
	d := s.live.state.Prune

	return s.viewer == viewerContext && d != nil && d.Shown() && d.Cache.LastResponseAt > 0
}

// dialogArea is the column dialogs draw in: the chat pane's left cell and width, on the terminal's rows.
func (s *session) dialogArea() dialog.Area {
	if s.rows < fullRows {
		return dialog.Area{W: s.columns, Rows: s.rows, Full: true}
	}

	rows := s.rows
	if above := s.vgeo.composer.Y; above >= minDialogRows && above < rows { // keep dialogs off the box
		rows = above
	}

	// The dialogs of extensions count on this width, whatever the margin of the chat is.
	return dialog.Area{X: 1, W: max(0, s.columns-2), Rows: rows} //nolint:mnd // a cell on both sides
}

// minDialogRows is the fewest rows above the box a dialog may be limited to; with less room it covers the box.
const minDialogRows = 20

// fullRows is the height under which a dialog takes the whole terminal.
const fullRows = 20

// putModals draws the dialogs over everything.
func (s *session) putModals(grid [][]segment) {
	var blocks []dialog.Block

	s.modal.Hover = s.hot.HoverOf(kindRow)
	s.modal.TabHover = s.hot.HoverOf(kindTab)

	if s.putViewer(grid) {
		return
	}

	if s.choose.open {
		blocks = append(blocks, s.chooserBlock())
	}

	for _, e := range s.dock {
		switch n := e.node.(type) {
		case fe.Selector:
			if s.drawsNative(e.id) || dialog.IsPermission(n) { // the box draws a permission in its place
				continue
			}

			s.syncFilter(e.id+"/selector", n.Query)
			s.settle(e.id, n)
			s.modal.Query = s.filterInput()
			blocks = append(blocks, s.modal.Selector(s.raised, e.id, n, s.dialogArea()))
		case fe.Settings:
			blocks = append(blocks, s.settingsBlock(e.id, n))
		default:
		}
	}

	if s.localSettings && !slices.ContainsFunc(s.dock, isPickerEntry) {
		blocks = append(blocks, s.settingsBlock(localSettingsID, s.localSettingsNode()))
	}

	blocks = append(blocks, s.overlayBlocks()...)

	s.putBlocks(grid, blocks)
}

// overlayBlocks are the extensions' overlays, minus the report screen that one of our overlays stands in for.
func (s *session) overlayBlocks() []dialog.Block {
	var blocks []dialog.Block

	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok && !s.hidesReport(e.id) {
			block := dialog.Overlay(s.raised, s.colors.raised, o, s.dialogArea())
			if isDocked(o) {
				o = s.boxDocked(o)
				gap := boxDockGap()
				block = s.boxDockLines(o, s.dockArea.W)
				block.X, block.Y = s.dockArea.X, s.dockArea.Y+gap
				block = s.dockWindow(block, s.dockArea.H-gap)
				block.Docked = true
			}

			block.Node = e.id
			blocks = append(blocks, block)
		}
	}

	if w, ok := s.waiting(s.dockArea.W - waitingFrame); ok {
		gap := boxDockGap()
		block := s.waitingBlock(w, s.dockArea.W)
		block.X, block.Y = s.dockArea.X, s.dockArea.Y+gap
		block.Lines = block.Lines[:min(len(block.Lines), max(0, s.dockArea.H-gap))]
		blocks = append(blocks, block)
	}

	return blocks
}

// dimBackground makes the page behind a modal fainter than it: all of it takes the colour of what is disabled.
func (s *session) dimBackground(grid [][]segment) {
	for r := range grid {
		for i := range grid[r] {
			grid[r][i].text = s.palette.Faded(ansi.Strip(grid[r][i].text))
		}
	}
}

// putBlocks registers blocks as panes and draws them over the grid.
func (s *session) putBlocks(grid [][]segment, blocks []dialog.Block) {
	s.mouse.blocks = blocks

	if len(blocks) > 0 {
		s.hot.Mask()

		if slices.ContainsFunc(blocks, func(b dialog.Block) bool { return !b.Docked }) {
			s.dimBackground(grid) // a dialog in the editor's place leaves the chat as it is
		}
	}

	for n := range blocks {
		block := blocks[n]
		if !block.Docked {
			block.Y = s.floatAt(grid, block)
			blocks[n].Y = block.Y
		}

		pane := blockPane(n, block, s.columns)
		block.Lines = s.register(pane)
		s.hotBlock(block, pane.area)
		s.hotHints(block)

		for i, line := range block.Lines {
			row := block.Y + i
			if row >= len(grid) {
				break
			}

			grid[row] = cover(grid[row], block.X, line, s.columns)
		}
	}
}

// floatAt is the row a dialog over grid starts at: the composer stays in view when the dialog fits above it, and goes
// when it does not. On a short terminal the dialog takes the screen, and nothing of the page stays around it. A passive
// overlay clears nothing.
func (s *session) floatAt(grid [][]segment, block dialog.Block) int {
	if s.rows < fullRows {
		if !block.Passive {
			clear(grid)
		}

		return block.Y
	}

	y := max(1, min(block.Y, s.vgeo.area.Y-len(block.Lines)))
	if top := s.vgeo.area.Y; !block.Passive && y+len(block.Lines) > top && top < len(grid) {
		clear(grid[max(0, top):]) // half of its frame would show around the dialog
	}

	return y
}

// hotBlock registers the clickable rows and tabs of a dialog drawn in area.
func (s *session) hotBlock(block dialog.Block, area layout.Rect) {
	if block.List != nil {
		for i, id := range block.List.Rows {
			s.hot.Add(hotTarget{
				ID: hotID(kindRow, id), Row: block.Y + block.List.Top + i, From: area.X, To: area.X + area.W,
			})
		}
	}

	for i, span := range block.Tabs {
		if span[0] == span[1] {
			continue
		}

		row := block.TabRow
		if block.TabRows != nil {
			row = block.TabRows[i]
		}

		s.hot.Add(hotTarget{
			ID: hotID(kindTab, strconv.Itoa(i)), Row: block.Y + row, From: block.X + span[0], To: block.X + span[1],
		})
	}
}

// cover puts text at column over the segments of a row: what the text hides is cut away, what sticks out stays.
func cover(segments []segment, column int, text string, columns int) []segment {
	const pieces = 3 // a segment cut in two, and the text

	width := ansi.StringWidth(text)
	out := make([]segment, 0, len(segments)+pieces)

	for _, seg := range segments {
		segWidth := ansi.StringWidth(seg.text)
		end := seg.column + segWidth

		if end <= column || seg.column >= column+width {
			out = append(out, seg)

			continue
		}

		if seg.column < column {
			out = append(out, segment{column: seg.column, text: ansi.Cut(seg.text, 0, column-seg.column) + style.Reset})
		}

		if end > column+width {
			at, skip := column+width, column+width-seg.column

			rest := ansi.Cut(seg.text, skip, segWidth)
			if ansi.StringWidth(rest) > segWidth-skip { // the edge splits a wide character, which ansi.Cut keeps
				at, rest = at+1, ansi.Cut(seg.text, skip+1, segWidth)
			}

			out = append(out, segment{column: at, text: rest})
		}
	}

	return append(out, segment{column: column, text: ansi.Truncate(text, max(0, columns-column), "") + style.Reset})
}
