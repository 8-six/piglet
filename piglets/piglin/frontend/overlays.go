package frontend

import (
	"slices"
	"strconv"
	"strings"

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

	chatArea := s.geometry(0).Chat

	rows := s.rows
	if above := s.vgeo.composer.Y; above >= minDialogRows && above < rows { // keep dialogs off the box
		rows = above
	}

	return dialog.Area{X: chatArea.X, W: chatArea.W, Rows: rows}
}

// minDialogRows is the fewest rows above the box a dialog may be limited to; with less room it covers the box.
const minDialogRows = 12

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
			blocks = append(blocks, s.modal.Selector(s.palette, e.id, n, s.dialogArea()))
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
			block := dialog.Overlay(s.palette, o, s.dialogArea())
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

// dimBackground makes the page behind a modal fainter than it: lines stay lines, and text and panels lose their
// colours.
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
			if s.rows >= fullRows { // keep the composer heading visible when the dialog fits above it
				block.Y = max(1, min(block.Y, s.vgeo.area.Y-len(block.Lines)))
				blocks[n].Y = block.Y
			}

			s.clearUnder(grid, block)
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

// clearUnder empties the rows a framed dialog covers, so no pieces of cards stay beside it, and on a short terminal the
// whole screen.
func (s *session) clearUnder(grid [][]segment, block dialog.Block) {
	if len(block.Lines) == 0 || !strings.HasPrefix(ansi.Strip(block.Lines[0]), style.FrameTopLeft) {
		return
	}

	from, to := block.Y, block.Y+len(block.Lines)
	if s.rows < fullRows {
		from, to = 0, len(grid)
	}

	for row := max(0, from); row < min(to, len(grid)); row++ {
		grid[row] = nil
	}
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

		s.hot.Add(hotTarget{
			ID: hotID(kindTab, strconv.Itoa(i)), Row: block.Y + block.TabRow, From: block.X + span[0], To: block.X + span[1],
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
			out = append(out, segment{column: column + width, text: ansi.Cut(seg.text, column+width-seg.column, segWidth)})
		}
	}

	return append(out, segment{column: column, text: ansi.Truncate(text, max(0, columns-column), "") + style.Reset})
}
