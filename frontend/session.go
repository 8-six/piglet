package frontend

import (
	"io"
	"math/rand/v2"
	"sync"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/agents"
	"github.com/8-six/pig-crush/frontend/chat"
	"github.com/8-six/pig-crush/frontend/checkpoints"
	"github.com/8-six/pig-crush/frontend/ctxwindow"
	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keybinds"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/prune"
	"github.com/8-six/pig-crush/frontend/quota"
	"github.com/8-six/pig-crush/frontend/report"
	"github.com/8-six/pig-crush/frontend/sidebar"
	"github.com/8-six/pig-crush/frontend/skills"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	defaultRows = 24 // until the terminal reports its size

	// A key PiG has not yet answered with a frame still counts as typed text: a "?" that follows it is text too.
	typedWindow = 300 * time.Millisecond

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
	dockArea          layout.Rect // where the editor sits this frame, which a docked overlay takes over
	chat              chat.Chat
	bar               sidebar.Sidebar
	hot               hotMap // every clickable run of the last frame
	live              liveState
	foot              fe.Footer // the last footer PiG sent; an extension overlay replaces the dock that carries it
	mouse             mouseState
	modal             dialog.Modal
	skill             skills.View
	keysView          keybinds.View
	ctx               ctxwindow.View
	quota             quota.View
	pruned            prune.Restore
	todos             todoView
	checkpoints       checkpoints.View
	agents            agents.View
	sessions          sessionList
	reportView        report.View
	viewer            viewerKind // the full-screen viewer showing, one at a time
	compact           bool       // the last frame had no sidebar
	sidebarFocused    bool       // the sidebar's focus mode keeps its scrollbar visible
	typedAt           time.Time  // when a key last went to PiG's editor, before any frame could show it
	redo              redoState
	sel               composerSel
	picker            pickerState
	fedUntil          time.Time  // until when plain keys are the ones PiG fed for an action
	choose            chooser    // the model or thinking overlay
	localSettings     bool       // the frontend's own settings dialog shows (no PiG node behind it)
	reportOverlay     string     // overlay id of the extension report screen taken over by a frontend viewer
	reportViewer      viewerKind // viewer that stands in for reportOverlay
	skipNative        string     // PiG selector our overlay does not take over (nothing to list) or has just closed
	hideNative        string     // PiG selector closed by our overlay, undrawn until its frame goes
	editorRow         int        // the dock row where the editor starts, as of the last frame
	md                style.Markdown
	theme             *fe.Theme
	pick              int // selects Crush's placeholder text; fixed for the run
	palette           style.Palette
	columns, rows     int
	painted           []string // rows as last written; nil forces a full redraw
	suspended, closed bool
	stopResize        func()
	stopLive          func()
	liveWake          chan struct{} // wakes the live watcher after a session change
	tick              int           // frame counter of the working indicator
	animating         bool          // the frame ticker runs
	animDone          chan struct{} // closed on Close to end the ticker
}

func newSession(env fe.Env) *session {
	s := &session{
		env: env, columns: env.Columns, rows: defaultRows,
		animDone: make(chan struct{}), liveWake: make(chan struct{}, 1),
	}
	s.pick = rand.Int() //nolint:gosec // picks a placeholder text
	s.refreshSize()

	if env.Out != nil {
		_, _ = io.WriteString(env.Out, enterScreen) // writes to a [strings.Builder] cannot fail
	}

	s.stopResize = s.watchResize()
	s.stopLive = s.watchLive()

	clock := time.NewTicker(clockInterval)

	go func() {
		defer clock.Stop()

		s.runClock(clock.C)
	}()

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
		switched := s.live.sessionFile != *frame.SessionFile
		s.live.sessionFile = *frame.SessionFile
		s.live.refresh(s.env.Getenv)

		if switched && s.live.state.UpdatedAt == 0 {
			s.wakeLive()
		}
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

	s.adoptNative()
	s.adoptReport()
	s.noteUndo()
	s.typedAt = time.Time{}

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

func (s *session) Suspend() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.suspended = true

	if s.env.Out != nil {
		_, _ = io.WriteString(s.env.Out, leaveScreen) // writes to a [strings.Builder] cannot fail
	}
}

func (s *session) Resume() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.suspended = false
	s.painted = nil

	if s.env.Out != nil {
		_, _ = io.WriteString(s.env.Out, enterScreen) // writes to a [strings.Builder] cannot fail
	}

	_ = s.paint() // a failed repaint is retried by the next one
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
		_, _ = io.WriteString(s.env.Out, leaveScreen) // writes to a [strings.Builder] cannot fail
	}

	return nil
}

// hostSource is the Toast source of PiG's own notices.
const hostSource = "host"
