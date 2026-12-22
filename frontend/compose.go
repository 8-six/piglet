package frontend

import (
	"fmt"
	"io"
	"regexp"
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/layout"
	"github.com/8-six/truffle/frontend/style"
	"github.com/8-six/truffle/frontend/truncate"
)

type entry struct {
	id   string
	node fe.Node
}

// nodes is the retained tree of one region, in display order.
type nodes []entry

func (n *nodes) apply(op fe.Op) {
	at := slices.IndexFunc(*n, func(e entry) bool { return e.id == op.ID })

	switch op.Kind {
	case fe.Remove:
		if at >= 0 {
			*n = slices.Delete(*n, at, at+1)
		}
	case fe.Update:
		if at >= 0 {
			(*n)[at].node = op.Node

			return
		}

		fallthrough
	case fe.Insert:
		if at >= 0 {
			*n = slices.Delete(*n, at, at+1)
		}

		*n = slices.Insert(*n, min(max(op.Index, 0), len(*n)), entry{id: op.ID, node: op.Node})
	default:
	}
}

// frame is the geometry for the dock's current height, with the dock's lines.
func (s *session) frame() (geo layout.Geometry, lines, popup []string) {
	width := layout.Compute(s.columns, s.rows, 0).Chat.W
	o, docked := s.dockedOverlay()

	dockW := width
	if !docked {
		dockW = boxWidth(width)
	}

	lines, popup = s.dockView(dockW)

	s.dockHints, s.waitHints = "", nil

	if docked {
		lines = make([]string, len(s.boxDockLines(s.boxDocked(o), width).Lines)+boxDockGap())
	} else if w, waits := s.waiting(width - waitingFrame); waits {
		s.waitHints = w.Hints
		lines = make([]string, len(s.waitingBlock(w, width).Lines)+boxDockGap())
		docked = true
	}

	foot := s.currentFooter()

	rows := max(len(lines), layout.EditorRows)
	if !docked {
		rows = max(len(lines), editor.MinTextRows)
	}

	geo = layout.Compute(s.columns, s.rows, rows+s.boxExtra(foot, width, rows, docked))
	geo, s.vgeo = s.boxGeometry(geo, foot, docked)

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
	s.syncAnimation()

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

// scrollableArea is the chat's scrollable area, one cell wider than the chat for the scrollbar the geometry leaves
// room for.
func scrollableArea(geo layout.Geometry) layout.Rect {
	area := geo.Chat
	area.W++

	return area
}

func (s *session) compose() []string {
	geo, dockRows, popup := s.frame()
	grid := make([][]segment, s.rows)
	s.dockArea = dockRect(geo)

	put := func(r layout.Rect, lines []string, tail bool) {
		shown := fit(r, lines)
		if tail {
			shown = fitTail(r, lines)
		}

		for i, line := range shown {
			grid[r.Y+i] = append(grid[r.Y+i], segment{column: r.X, text: line + style.Reset})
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

	scrollable := scrollableArea(geo)

	putPane(paneID{kind: paneChat}, scrollable, geo.Chat, s.chat.Render(geo.Chat.W, geo.Chat.H), false)

	if s.vgeo.card != nil {
		put(s.vgeo.composer, s.vgeo.card, false)
	} else {
		putPane(paneID{kind: paneEditor}, s.vgeo.composer, s.vgeo.composer, dockRows, true)
	}

	s.putBox(s.vgeo, foot, put)
	s.registerHot(scrollable)

	s.putPopup(grid, layout.Popup(geo, len(popup)), popup)

	s.putModals(grid)
	s.hot.Prune()

	return joinRows(grid)
}

// prepareChat gives the chat what the frame draws: the hovered card, the footer and the working indicator.
func (s *session) prepareChat(foot fe.Footer) {
	s.chat.SetHover(s.hot.HoverOf(kindCard))
	s.chat.SetFooter(foot)
	s.chat.SetWaiting(s.waitingTool())

	if s.waitingNow() { // the agent waits for the user, it does not work
		s.chat.SetWorking("")
	} else {
		s.chat.SetWorking(s.workingRow())
	}

	// A question takes the editor's place and hides the indicator, while the call that asked it still runs.
	_, composing := editorNode(s.dock)
	s.chat.SetIdle(composing && !isWorking(s.dock) && !s.waitingNow())
	s.chat.SetSpinner(s.spinner())

	s.chat.SetWork(runStatuses(s.live.view()), bgCommands(foot))
}

// registerHot registers the clickable runs of the chat at their screen cells: a chat entry is clickable on every row it
// covers.
func (s *session) registerHot(column layout.Rect) {
	for row := range column.H {
		if id, ok := s.chat.Target(row); ok {
			s.hot.Add(hotTarget{ID: hotID(kindCard, id), Row: column.Y + row, From: column.X, To: column.X + column.W})
		}
	}
}

// putPopup draws the autocomplete list over the chat in area, restyled as the shared S5 list: selected row on a SelBg
// band with a ▸ prefix, descriptions cut with an ellipsis, and the position counter right-aligned in the meta column.
func (s *session) putPopup(grid [][]segment, area layout.Rect, popup []string) {
	if area.H <= 0 {
		return
	}

	lines := s.stylePopup(popup[:area.H], area.W)
	for i, line := range lines {
		rendered := ansi.Truncate(line, area.W, style.Ellipsis)
		padding := strings.Repeat(" ", max(0, area.W-ansi.StringWidth(rendered)))
		grid[area.Y+i] = cover(grid[area.Y+i], area.X, rendered+style.Reset+padding, s.columns)
	}
}

var popupCounter = regexp.MustCompile(`\(?(\d+)/(\d+)\)?`)

// stylePopup turns PiG's autocomplete rows into the shared list look.
func (s *session) stylePopup(lines []string, width int) []string {
	out := make([]string, len(lines))

	for i, raw := range lines {
		plain := ansi.Strip(raw)
		selected := strings.Contains(plain, "→")
		plain = strings.Replace(plain, "→", "", 1)

		if m := popupCounter.FindStringSubmatch(plain); m != nil && len(strings.Fields(plain)) == 1 {
			counter := m[1] + "/" + m[2]
			counter = s.palette.Fg(style.TextMuted, counter)
			out[i] = strings.Repeat(" ", max(0, width-ansi.StringWidth(counter)-1)) + counter + " "

			continue
		}

		text := strings.TrimLeft(plain, " ")
		if selected {
			text = style.ListCursor + " " + text
			text = truncate.End(text, max(1, width-1))
			out[i] = s.palette.Fill(style.SelBg, style.SelFg, truncate.End(text, width-1)+" ")

			continue
		}

		text = "  " + truncate.End(text, max(1, width-1))
		out[i] = s.palette.Fg(style.TextMuted, text)
	}

	return out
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
// conversation yet: the chat leaves those notices out.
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

	if data := s.live.state.Context; data != nil && data.Window > 0 {
		s.foot.ContextUsage = fe.ContextUsage{
			Tokens: data.Used, ContextWindow: data.Window,
			Percent: float64(data.Used) * 100 / float64(data.Window),
		}
	}

	return s.foot
}

// dockRect is where a docked overlay draws: the editor's place.
func dockRect(geo layout.Geometry) layout.Rect { return geo.Editor }

// geometry is the frame's layout for an editor editorRows tall.
func (s *session) geometry(editorRows int) layout.Geometry {
	return layout.Compute(s.columns, s.rows, editorRows)
}
