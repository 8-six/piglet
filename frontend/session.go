package frontend

import (
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/signal"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/chat"
	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/mouse"
	"github.com/8-six/pig-crush/frontend/sidebar"
	"github.com/8-six/pig-crush/frontend/style"
	"github.com/8-six/pig-crush/frontend/working"
)

const (
	defaultRows = 24 // until the terminal reports its size

	// The kitty keyboard flag stack is per screen, so PiG's push on the main screen does not reach this alternate one.
	// Flags 7 are the ones PiG itself pushes: disambiguate, event types, alternate keys.
	pushKeyboard = "\x1b[>7u"
	popKeyboard  = "\x1b[<u"

	enterScreen = "\x1b[?1049h\x1b[?25l\x1b[2J" + pushKeyboard + enableMouse
	leaveScreen = disableMouse + popKeyboard + "\x1b[?25h\x1b[?1049l"
)

type session struct {
	env fe.Env

	mu                sync.Mutex // guards every field below; PiG's owner loop and the resize goroutine both paint
	dock, overlay     nodes
	chat              chat.Chat
	bar               sidebar.Sidebar
	live              liveState
	foot              fe.Footer // the last footer PiG sent; an extension overlay replaces the dock that carries it
	mouse             mouseState
	modal             dialog.Modal
	skill             dialog.SkillView
	skillOpen         bool
	redo              redoState
	sel               composerSel
	picker            pickerState
	fedUntil          time.Time // until when plain keys are the ones PiG fed for an action
	hoverSkill        string    // name of the skill under the pointer
	choose            chooser   // the model or thinking overlay
	hoverPick         string    // the model or reasoning row of the sidebar under the pointer
	editorRow         int       // the dock row where the editor starts, as of the last frame
	hoverSection      string    // title of the sidebar section header under the pointer
	md                style.Markdown
	theme             *fe.Theme
	pick              int // selects Crush's placeholder text; fixed for the run
	palette           style.Palette
	columns, rows     int
	painted           []string // rows as last written; nil forces a full redraw
	suspended, closed bool
	stopResize        func()
	stopLive          func()
	tick              int           // frame counter of the working indicator
	animating         bool          // the frame ticker runs
	animDone          chan struct{} // closed on Close to end the ticker
}

func newSession(env fe.Env) *session {
	s := &session{env: env, columns: env.Columns, rows: defaultRows, animDone: make(chan struct{})}
	s.pick = rand.Int() //nolint:gosec // picks a placeholder text
	s.refreshSize()

	if env.Out != nil {
		_, _ = io.WriteString(env.Out, enterScreen)
	}

	s.stopResize = s.watchResize()
	s.stopLive = s.watchLive()

	return s
}

func (s *session) InputReady() {}

func (s *session) Columns() (main, dock int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refreshSize()

	geo, _, _ := s.frame()
	width := geo.Chat.W

	return width, width
}

func (s *session) Apply(frame fe.Frame) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if frame.SessionFile != nil {
		s.live.sessionFile = *frame.SessionFile
		s.live.refresh(s.env.Getenv)
	}

	s.applySettings()

	if frame.Theme != nil {
		s.palette = style.Resolve(frame.Theme)
		s.chat.SetTheme(frame.Theme)
		s.theme = frame.Theme
		s.skill.Reset()
	}

	for _, op := range frame.Ops {
		switch op.Region {
		case fe.RegionMain:
			s.surfaceWarning(op)
			s.chat.Apply(op)
		case fe.RegionDock:
			s.dock.apply(op)
		case fe.RegionOverlay:
			s.overlay.apply(op)
		default:
		}
	}

	s.noteUndo()

	if ed, ok := editorNode(s.dock); ok {
		s.forgetSelection(ed)
	}

	s.refreshSize()
	s.syncAnimation()

	return s.paint()
}

// StructuredTranscript asks PiG for one AssistantTurn node per assistant message and Toast nodes for notices.
func (s *session) StructuredTranscript() fe.StructuredTranscriptOptions {
	return fe.StructuredTranscriptOptions{Toasts: true, AssistantTurns: true}
}

// HandleInput takes mouse reports, the chat's scroll keys and a space that expands the focused card; every other key
// stays with PiG's editor and selectors, which report the result in the next frame.
func (s *session) HandleInput(input string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	if events, ok := mouse.Parse(input); ok {
		s.handleMouse(events)

		return true
	}

	if s.overlayOpen() {
		return s.overlayInput(input)
	}

	if _, _, open := s.pickerNode(); open && !s.skillOpen {
		taken := s.pickerInput(input)
		if taken {
			_ = s.paint()
		}

		return taken
	}

	if s.spaceExpands(input) {
		s.chat.Toggle(s.mouse.focusedCard)
		_ = s.paint()

		return true
	}

	if input != " " {
		s.mouse.focusedCard = ""
	}

	ed, hasEditor := editorNode(s.dock)

	if hasEditor && editor.IsNewline(input) {
		s.env.Edit(editor.NewlineEdit(ed.Text, ed.Cursor))
		s.sel = composerSel{}

		return true
	}

	if hasEditor && s.composerKey(input, ed) {
		return true
	}

	s.sel = composerSel{}

	return s.editOrScroll(input)
}

func (s *session) Suspend() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.suspended = true

	if s.env.Out != nil {
		_, _ = io.WriteString(s.env.Out, leaveScreen)
	}
}

func (s *session) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.suspended = false
	s.painted = nil

	if s.env.Out != nil {
		_, _ = io.WriteString(s.env.Out, enterScreen)
	}

	_ = s.paint()
}

func (s *session) Close() error {
	s.stopResize()
	s.stopLive()

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return nil
	}

	s.closed = true

	close(s.animDone)

	if s.env.Out != nil && !s.suspended {
		_, _ = io.WriteString(s.env.Out, leaveScreen)
	}

	return nil
}

func (s *session) watchResize() func() {
	signals := make(chan os.Signal, 1)
	signal.Notify(signals, syscall.SIGWINCH)

	done := make(chan struct{})

	go func() {
		for {
			select {
			case <-done:
				return
			case <-signals:
				s.mu.Lock()
				if s.refreshSize() {
					_ = s.paint()
				}
				s.mu.Unlock()
			}
		}
	}()

	return func() {
		signal.Stop(signals)
		close(done)
	}
}

// refreshSize reports whether the terminal changed size, and drops the painted rows when it did.
func (s *session) refreshSize() bool {
	columns, rows, ok := terminalSize()
	if !ok || (columns == s.columns && rows == s.rows) {
		return false
	}

	s.columns, s.rows = columns, rows
	s.painted = nil
	s.mouse.clearSelection()

	return true
}

// frame is the geometry for the dock's current height, with the dock's lines. The dock never shrinks below the
// editor's default height, so opening a selector does not jump the chat.
func (s *session) frame() (geo layout.Geometry, lines, popup []string) {
	width := layout.ComputeFor(s.columns, s.rows, 0, s.live.cfg.SidebarAllowed()).Chat.W
	lines, popup = s.dockView(width)
	geo = layout.ComputeFor(s.columns, s.rows, max(len(lines), layout.EditorRows), s.live.cfg.SidebarAllowed())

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

	foot := s.currentFooter()

	s.chat.SetFooter(foot)
	s.chat.SetWorking(s.workingRow())
	s.chat.SetSpinner(working.Spinner(s.palette, s.live.cfg.Animation(), s.tick))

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

	if geo.Status.H > 0 {
		status := layout.Rect{X: geo.Status.X + 1, Y: geo.Status.Bottom() - 1, W: max(0, geo.Status.W-1), H: 1}
		put(status, []string{s.helpRow(foot, status.W)}, false)
	}

	s.putPopup(grid, layout.Popup(geo, len(popup)), popup)

	s.putModals(grid)
	s.putToast(grid, geo)

	return joinRows(grid)
}

// helpRow is the hint row, with the extension statuses unless the settings hide them.
func (s *session) helpRow(foot fe.Footer, width int) string {
	statuses := foot.ExtensionStatuses
	if !s.live.cfg.ShowStatuses() {
		statuses = nil
	}

	return editor.HelpRow(s.palette, width, statuses, s.editorState())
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

// hostSource is the Toast source of PiG's own notices.
const hostSource = "host"

// surfaceWarning shows an extension's warning or error notice as a toast, once, while the transcript has no
// conversation yet: the chat leaves those notices out. Info notices are the startup lists and PiG's own (source
// "host", such as the tmux hint) stay out.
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
