package frontend

import (
	"fmt"
	"io"
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/sidebar"
	"github.com/8-six/pig-crush/frontend/working"
)

// frame is the geometry for the dock's current height, with the dock's lines. The dock never shrinks below the editor's
// default height, so opening a selector does not jump the chat.
func (s *session) frame() (geo layout.Geometry, lines, popup []string) {
	width := layout.ComputeFor(s.columns, s.rows, 0, s.sidebarWidth()).Chat.W
	lines, popup = s.dockView(width)

	if o, ok := s.dockedOverlay(); ok {
		lines = make([]string, len(dialog.Overlay(s.palette, o, s.columns, s.rows).Lines))
	}

	geo = layout.ComputeFor(s.columns, s.rows, max(len(lines), layout.EditorRows), s.sidebarWidth())
	s.compact = geo.Compact

	return geo, lines, popup
}

// segment is text placed at a column of a row.
type segment struct {
	column int
	text   string
}

// paint writes the rows that changed since the last paint.
func (s *session) paint() error {
	if s.suspended || s.closed || s.env.Out == nil {
		return nil
	}

	rows := s.compose()
	if slices.Equal(rows, s.painted) {
		return nil
	}

	out := []string{"\x1b[?2026h"}

	if s.painted == nil {
		out = append(out, "\x1b[2J")
	}

	for i, row := range rows {
		if s.painted != nil && s.painted[i] == row {
			continue
		}

		out = append(out, fmt.Sprintf("\x1b[%d;1H%s", i+1, row))
	}

	out = append(out, "\x1b[?2026l")

	s.painted = rows

	_, err := io.WriteString(s.env.Out, strings.Join(out, ""))
	if err != nil {
		return fmt.Errorf("paint frame: %w", err)
	}

	return nil
}

func (s *session) compose() []string {
	geo, dockRows, popup := s.frame()
	grid := make([][]segment, s.rows)
	s.dockArea = geo.Editor

	put := func(r layout.Rect, lines []string, tail bool) {
		shown := fit(r, lines)
		if tail {
			shown = fitTail(r, lines)
		}

		for i, line := range shown {
			grid[r.Y+i] = append(grid[r.Y+i], segment{column: r.X, text: line + "\x1b[0m"})
		}
	}

	s.mouse.panes = s.mouse.panes[:0]

	// putPane is put for an area the pointer can select in; text is the part that selects.
	putPane := func(id paneID, area, text layout.Rect, lines []string, tail bool) {
		raw := fit(area, lines)
		if tail {
			raw = fitTail(area, lines)
		}

		put(area, s.register(pane{id: paneID{kind: id.kind}, area: area, text: text, raw: raw}), false)
	}

	s.hot.Reset()

	foot := s.currentFooter()

	s.prepareChat(foot)

	if geo.Compact {
		details := sidebar.HeaderDetails(s.palette, foot, s.live.view(), geo.Header.W)
		put(geo.Header, []string{layout.Header(s.palette, geo.Header.W, details)}, false)
	}

	scrollable := geo.Chat
	scrollable.W++ // the scrollbar sits in the cell the geometry leaves free right of the chat

	putPane(paneID{kind: paneChat}, scrollable, geo.Chat, s.chat.Render(geo.Chat.W, geo.Chat.H), false)

	barText := geo.Sidebar
	barText.W = max(0, barText.W-sidebarGutter)

	putPane(paneID{kind: paneSidebar}, geo.Sidebar, barText, s.sidebarRows(geo.Sidebar, foot), false)
	putPane(paneID{kind: paneEditor}, geo.Editor, geo.Editor, dockRows, true)
	s.registerHot(scrollable, geo.Sidebar)

	if geo.Status.H > 0 {
		status := layout.Rect{X: geo.Status.X + 1, Y: geo.Status.Bottom() - 1, W: max(0, geo.Status.W-1), H: 1}
		put(status, []string{s.helpRow(foot, status)}, false)
	}

	s.putPopup(grid, layout.Popup(geo, len(popup)), popup)

	s.putModals(grid)
	s.putToast(grid, geo)
	s.hot.Prune()

	return joinRows(grid)
}

// prepareChat gives the chat what the frame draws: the hovered card, the footer and the working indicator.
func (s *session) prepareChat(foot fe.Footer) {
	s.chat.SetHover(s.hot.HoverOf(kindCard))
	s.chat.SetFooter(foot)
	s.chat.SetWorking(s.workingRow())
	s.chat.SetSpinner(working.Spinner(s.palette, s.live.cfg.Animation(), s.tick))
}

// registerHot registers the clickable runs of the chat and the sidebar at their screen cells: a chat entry is clickable
// on every row it covers.
func (s *session) registerHot(column, bar layout.Rect) {
	for row := range column.H {
		if id, ok := s.chat.Target(row); ok {
			s.hot.Add(hotTarget{ID: hotID(kindCard, id), Row: column.Y + row, From: column.X, To: column.X + column.W})
		}
	}

	for _, hit := range s.bar.Hits() {
		id := hotID(kindSection, hit.Section)
		if hit.Skill != "" {
			id = hotID(kindSkill, hit.Skill)
		}

		if hit.Quota {
			id = hotID(kindQuota, quotaTarget)
		}

		if hit.Checkpoints {
			id = hotID(kindCheckpoints, checkpointsTarget)
		}

		if hit.Agents {
			id = hotID(kindAgents, agentsTarget)
		}

		s.hot.Add(hotTarget{ID: id, Row: bar.Y + hit.Row, From: bar.X + hit.From, To: bar.X + min(hit.To, bar.W)})
	}
}

// putPopup draws the autocomplete list over the chat in area, each row padded so the chat does not show through.
func (s *session) putPopup(grid [][]segment, area layout.Rect, popup []string) {
	if area.H <= 0 {
		return
	}

	for i, line := range fit(area, popup[:area.H]) {
		padding := strings.Repeat(" ", max(0, area.W-ansi.StringWidth(line)))
		grid[area.Y+i] = cover(grid[area.Y+i], area.X, line+"\x1b[0m"+padding, s.columns)
	}
}

// joinRows turns the grid into the escape sequence that draws each row.
func joinRows(grid [][]segment) []string {
	rows := make([]string, len(grid))

	for i, segments := range grid {
		parts := []string{"\x1b[2K"}

		for _, seg := range segments {
			parts = append(parts, fmt.Sprintf("\x1b[%dG%s", seg.column+1, seg.text))
		}

		rows[i] = strings.Join(parts, "")
	}

	return rows
}

// surfaceWarning shows an extension's warning or error notice as a toast, once, while the transcript has no
// conversation yet: the chat leaves those notices out. Info notices are the startup lists and PiG's own (source "host",
// such as the tmux hint) stay out.
func (s *session) surfaceWarning(op fe.Op) {
	toast, ok := op.Node.(fe.Toast)
	if !ok || toast.Level == fe.ToastInfo || toast.Source == "" || toast.Source == hostSource {
		return
	}

	if s.chat.Started() || s.mouse.seenToasts[op.ID] {
		return
	}

	if s.mouse.seenToasts == nil {
		s.mouse.seenToasts = map[string]bool{}
	}

	s.mouse.seenToasts[op.ID] = true

	text := toast.Text
	if text == "" {
		text = ansi.Strip(strings.Join(toast.Lines, " "))
	}

	text = strings.Join(strings.Fields(text), " ")
	s.showLevelToast(text, toast.Level)
}

// currentFooter is the footer PiG mounted in the dock or the transcript, else the last one seen.
func (s *session) currentFooter() fe.Footer {
	foot, ok := footer(s.dock)
	if !ok {
		foot, ok = s.chat.Footer()
	}

	if ok {
		s.foot = foot
	}

	return s.foot
}

// sidebarWidth is the configured width of the sidebar, 0 when the setting keeps it away.
func (s *session) sidebarWidth() int {
	if !s.live.cfg.SidebarAllowed() {
		return 0
	}

	return s.live.cfg.SidebarCells()
}
