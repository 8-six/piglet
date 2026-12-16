package frontend

import (
	"slices"
	"strconv"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/layout"
)

// dialogArea is the column dialogs draw in: the chat pane's left cell and width, on the terminal's rows.
func (s *session) dialogArea() dialog.Area {
	chat := layout.ComputeFor(s.columns, s.rows, 0, s.sidebarWidth()).Chat

	return dialog.Area{X: chat.X, W: chat.W, Rows: s.rows}
}

// putModals draws the dialog of the dock's selector or settings, then the overlays, over everything else; each row
// replaces whatever lies under it. A fullscreen overlay covers the whole screen.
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
			if s.drawsNative(e.id) {
				continue
			}

			s.syncFilter(e.id+"/selector", n.Query)
			s.settle(e.id, n)
			s.modal.Query = s.filterInput()
			blocks = append(blocks, s.modal.Selector(s.palette, e.id, s.themePicker(n), s.dialogArea()))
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
			if o.Anchor == dockedAnchor {
				block.X, block.Y = s.dockArea.X, s.dockArea.Y
				block.Lines = block.Lines[:min(len(block.Lines), s.dockArea.H)]
			}

			block.Node = e.id
			blocks = append(blocks, block)
		}
	}

	return blocks
}

// putBlocks registers blocks as panes and draws them over the grid.
func (s *session) putBlocks(grid [][]segment, blocks []dialog.Block) {
	s.mouse.blocks = blocks

	if len(blocks) > 0 {
		s.hot.Mask()
	}

	for n := range blocks {
		block := blocks[n]
		pane := blockPane(n, block, s.columns)
		block.Lines = s.register(pane)
		s.hotBlock(block, pane.area)

		for i, line := range block.Lines {
			row := block.Y + i
			if row >= len(grid) {
				break
			}

			grid[row] = cover(grid[row], block.X, line, s.columns)
		}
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
			out = append(out, segment{column: seg.column, text: ansi.Cut(seg.text, 0, column-seg.column) + "\x1b[0m"})
		}

		if end > column+width {
			out = append(out, segment{column: column + width, text: ansi.Cut(seg.text, column+width-seg.column, segWidth)})
		}
	}

	return append(out, segment{column: column, text: ansi.Truncate(text, max(0, columns-column), "") + "\x1b[0m"})
}
