package frontend

import (
	"fmt"
	"strings"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/sidebar"
	"github.com/8-six/pig-crush/frontend/style"
)

// putModals draws the dialog of the dock's selector or settings, then the overlays, over everything else; each row
// replaces whatever lies under it. A fullscreen overlay covers the whole screen.
func (s *session) putModals(grid [][]segment) {
	var blocks []dialog.Block

	if s.skillOpen {
		s.putBlocks(grid, []dialog.Block{s.skill.Render(s.palette, &s.md, s.theme, s.columns, s.rows)})

		return
	}

	if s.choose.open {
		blocks = append(blocks, s.chooserBlock())
	}

	for _, e := range s.dock {
		switch n := e.node.(type) {
		case fe.Selector:
			s.syncFilter(e.id+"/selector", n.Query)
			s.modal.Query = s.filterInput()
			blocks = append(blocks, s.modal.Selector(s.palette, e.id, n, s.columns, s.rows))
		case fe.Settings:
			blocks = append(blocks, s.settingsBlock(e.id, n))
		default:
		}
	}

	for _, e := range s.overlay {
		if o, ok := e.node.(fe.Overlay); ok {
			block := dialog.Overlay(s.palette, o, s.columns, s.rows)
			block.Node = e.id
			blocks = append(blocks, block)
		}
	}

	s.putBlocks(grid, blocks)
}

// putBlocks registers blocks as panes and draws them over the grid.
func (s *session) putBlocks(grid [][]segment, blocks []dialog.Block) {
	s.mouse.blocks = blocks

	for n := range blocks {
		block := blocks[n]
		block.Lines = s.register(blockPane(n, block, s.columns))

		for i, line := range block.Lines {
			row := block.Y + i
			if row >= len(grid) {
				break
			}

			grid[row] = cover(grid[row], block.X, line, s.columns)
		}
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

// putToast draws the notice over the help row, as Crush's status bar does: a badge, then the message on a faint
// success fill.
func (s *session) putToast(grid [][]segment, geo layout.Geometry) {
	if s.mouse.toast == "" || geo.Status.H == 0 {
		return
	}

	row := geo.Status.Bottom() - 1
	if row < 0 || row >= len(grid) {
		return
	}

	label, bg, soft := " OKAY! ", style.Success, style.SuccessMostSubtle

	switch s.mouse.toastLevel { //nolint:exhaustive // anything but a warning or an error is the OKAY badge
	case fe.ToastWarning:
		label, bg, soft = " WARNING ", style.Warning, style.WarningSubtle
	case fe.ToastError:
		label, bg, soft = " ERROR ", style.Error, style.DestructiveSubtle
	default:
	}

	badge := s.palette.Fill(bg, style.OnPrimary, "\x1b[1m"+label+"\x1b[22m")
	room := max(0, geo.Status.W-1-ansi.StringWidth(ansi.Strip(badge)))
	message := ansi.Truncate(" "+s.mouse.toast, room, "…")
	message += strings.Repeat(" ", max(0, room-ansi.StringWidth(message)))

	text := badge + s.palette.Bg(soft, s.palette.Fg(style.FgBase, message))
	grid[row] = cover(grid[row], geo.Status.X+1, text, s.columns)
}

// openSkill reads the skill's SKILL.md and shows it in the viewer; it reports whether the screen changed. A skill with
// no readable file shows a toast instead.
func (s *session) openSkill(skill sidebar.Skill) {
	src, err := dialog.ReadSkill(skill.Path)
	if err != nil {
		s.showLevelToast(fmt.Sprintf("Cannot open skill %s: %v", skill.Name, err), fe.ToastError)

		return
	}

	fields, body := dialog.ParseSkill(src)
	s.skill.Open(skill.Name, fields, body)
	s.skillOpen = true
	s.hoverSkill = ""
	s.mouse.clearSelection()
}

// closeSkill hides the viewer and reports whether it was open.
func (s *session) closeSkill() bool {
	was := s.skillOpen
	s.skillOpen = false
	s.mouse.clearSelection()

	return was
}

// skillInput handles a key while the viewer is open and reports whether the viewer took it.
func (s *session) skillInput(input string) bool {
	key, taken := dialog.ViewKey(input)
	if taken {
		s.skillKey(key)
	}

	return taken
}

// skillKey acts on a key while the viewer is open.
func (s *session) skillKey(key dialog.Key) {
	switch key { //nolint:exhaustive // KeyNone does nothing
	case dialog.KeyClose:
		s.closeSkill()
	case dialog.KeyUp:
		s.skill.Scroll(-1)
	case dialog.KeyDown:
		s.skill.Scroll(1)
	case dialog.KeyPageUp:
		s.skill.Page(-1)
	case dialog.KeyPageDown:
		s.skill.Page(1)
	case dialog.KeyTop:
		s.skill.Top()
	case dialog.KeyBottom:
		s.skill.Bottom()
	default:
		return
	}

	s.mouse.clearSelection()
	_ = s.paint()
}
