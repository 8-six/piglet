package frontend

import (
	"fmt"
	"io"
	"slices"
	"strconv"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/termtext"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/style"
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
func (s *session) frame() (geo layout.Geometry, lines []string) {
	width := layout.Compute(s.columns, s.rows, 0).Chat.W
	o, docked := s.dockedOverlay()

	dockW := width
	if !docked {
		dockW = boxWidth(width)
	}

	lines = s.dockView(dockW)

	s.dockHints, s.waitHints = nil, nil

	if docked {
		lines = make([]string, len(s.boxDockLines(s.boxDocked(o), width).Lines)+boxDockGap())
	} else if w, waits := s.waiting(width - waitingFrame); waits {
		s.waitHints = w.Hints
		lines = make([]string, len(s.waitingBlock(w, width).Lines)+boxDockGap())
		docked = true
	}

	rows := max(len(lines), layout.EditorRows)
	if !docked {
		rows = max(len(lines), s.minTextRows())
	}

	geo = layout.Compute(s.columns, s.rows, rows+s.boxExtra(width, rows, docked))
	geo, s.vgeo = s.boxGeometry(geo, docked)

	return geo, lines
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

// scrollableArea is the chat plus the scrollbar cell.
func scrollableArea(geo layout.Geometry) layout.Rect {
	area := geo.Chat
	area.W++

	return area
}

func (s *session) compose() []string {
	if s.columns < layout.MinWidth || s.rows < layout.MinHeight {
		return s.tooSmall()
	}

	geo, dockRows := s.frame()
	grid := make([][]segment, s.rows)
	s.dockArea = dockRect(geo)

	put := func(r layout.Rect, lines []string) { // lines that fit in r
		for i, line := range lines {
			grid[r.Y+i] = append(grid[r.Y+i], segment{column: r.X, text: line + style.Reset})
		}
	}

	s.mouse.panes = s.mouse.panes[:0]

	// putPane is put for an area the pointer can select in, with lines of any size; text is the part that selects.
	putPane := func(id paneID, area, text layout.Rect, lines []string) {
		put(area, s.register(pane{id: paneID{kind: id.kind}, area: area, text: text, raw: fit(area, lines)}))
	}

	s.hot.Reset()

	foot := s.currentFooter()

	s.prepareChat(foot)

	scrollable := scrollableArea(geo)

	putPane(paneID{kind: paneChat}, scrollable, geo.Chat, s.chat.Render(geo.Chat.W, geo.Chat.H))

	composer := s.vgeo.composer

	switch {
	case !s.vgeo.shown: // a docked dialog draws there
	case s.vgeo.card != nil:
		putPane(paneID{kind: paneWork}, composer, composer, s.boxFilled(s.vgeo.card, composer))
	default:
		putPane(paneID{kind: paneEditor}, composer, composer, s.boxFilled(fitTail(composer, dockRows), composer))
	}

	s.putBox(s.vgeo, foot, put)
	s.registerHot(scrollable)

	s.putCompletion(grid, geo)

	s.putModals(grid)
	s.putToasts(grid)
	s.hot.Prune()

	return joinRows(grid)
}

// tooSmall is the whole screen of a terminal that nothing fits in.
func (s *session) tooSmall() []string {
	s.mouse.panes = s.mouse.panes[:0]
	s.hot.Reset()

	text := []string{
		s.palette.Bold(style.Text, "Terminal too small"),
		s.palette.Fg(style.TextMuted,
			fmt.Sprintf("%dx%d, needs %dx%d", s.columns, s.rows, layout.MinWidth, layout.MinHeight)),
	}
	grid := make([][]segment, s.rows)
	top := max(0, (s.rows-len(text))/2) //nolint:mnd // centred

	for i, line := range text {
		if row := top + i; row < len(grid) {
			line = ansi.Truncate(line, s.columns, style.Ellipsis)
			column := (s.columns - ansi.StringWidth(line)) / 2 //nolint:mnd // centred
			grid[row] = []segment{{column: column, text: line + style.Reset}}
		}
	}

	return joinRows(grid)
}

// prepareChat gives the chat what the frame draws: the hovered card, the footer and the working indicator.
func (s *session) prepareChat(foot fe.Footer) {
	s.chat.SetHover(s.hot.HoverOf(kindCard))
	s.chat.SetFooter(s.turnFooter(foot))
	s.chat.SetNoModel(s.live.state.UpdatedAt > 0 && !hasModel(foot))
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

	s.chat.SetWork(workStatuses(s.live.view()))
}

// turnFooter is foot with the names the composer shows, as each turn says which model it ran on.
func (s *session) turnFooter(foot fe.Footer) fe.Footer {
	if hasModel(foot) {
		foot.Provider, foot.Model = modelID(foot, s.chooseList().Current)
	}

	return foot
}

// registerHot registers the clickable chat rows.
func (s *session) registerHot(column layout.Rect) {
	for row := range column.H {
		if id, ok := s.chat.Target(row); ok {
			s.hot.Add(hotTarget{ID: hotID(kindCard, id), Row: column.Y + row, From: column.X, To: column.X + column.W})
		}
	}
}

// joinRows turns the grid into the escape sequence that draws each row. Text from outside may hold control sequences,
// so only its colours and links pass.
func joinRows(grid [][]segment) []string {
	rows := make([]string, len(grid))
	ascii := icon.Set() == icon.ASCII

	var row []byte // reused, as this runs for every row of every frame

	for i, segments := range grid {
		row = append(row[:0], "\x1b[2K"...)

		for _, seg := range segments {
			row = strconv.AppendInt(append(row, "\x1b["...), int64(seg.column+1), 10) //nolint:mnd // decimal
			row = append(append(row, 'G'), termtext.Styled(seg.text)...)
		}

		rows[i] = string(row)

		if ascii {
			rows[i] = style.ASCII(rows[i])
		}
	}

	return rows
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
