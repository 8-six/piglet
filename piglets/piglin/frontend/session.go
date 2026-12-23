package frontend

import (
	"io"
	"sync"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/modellist"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/agents"
	"github.com/8-six/piglin/frontend/chat"
	"github.com/8-six/piglin/frontend/ctxwindow"
	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/keybinds"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/prune"
	"github.com/8-six/piglin/frontend/quota"
	"github.com/8-six/piglin/frontend/report"
	"github.com/8-six/piglin/frontend/style"
)

type session struct {
	env fe.Env

	mu                sync.Mutex // guards every field below; PiG's owner loop and the resize goroutine both paint
	dock, overlay     nodes
	dockArea          layout.Rect // where the editor sits this frame, which a docked overlay takes over
	chat              chat.Chat
	hot               hotMap // every clickable run of the last frame
	live              liveState
	foot              fe.Footer // the last footer PiG sent; an extension overlay replaces the dock that carries it
	mouse             mouseState
	modal             dialog.Modal
	keysView          keybinds.View
	ctx               ctxwindow.View
	quota             quota.View
	pruned            prune.Restore
	agents            agents.View
	sessions          sessionList
	reportView        report.View
	viewer            viewerKind // the full-screen viewer showing, one at a time
	workTitle         string     // the title of the open work page, on the box's border
	workingSince      time.Time  // when the indicator row came up, zero while PiG is idle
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
	theme             *fe.Theme
	pick              int // selects Crush's placeholder text; fixed for the run
	palette           style.Palette
	colorless         bool // the terminal shows no colours; the palette stays empty
	columns, rows     int
	painted           []string // rows as last written; nil forces a full redraw
	suspended, closed bool
	stopResize        func()
	stopLive          func()
	liveWake          chan struct{} // wakes the live watcher after a session change
	tick              int           // frame counter of the working indicator
	vgeo              boxGeo        // where the box put the composer
	workOpen          bool          // the box layout shows the work card in place of the composer
	workPage          string        // the work page last open: pageAgents, pageJobs or pageTodos
	workSel           int           // the cursor on the work page's list
	workTop           int           // the first row shown of a work page that scrolls: the to-dos, the details
	workRows          int           // how many rows the work page that scrolls has
	workShown         int           // how many of them fit
	workDetail        bool          // the work page shows the details of one item
	workItem          string        // the id of that item
	askNode           string        // the permission prompt that shows
	askBody           dialog.Body   // how far its call is scrolled
	lastAsk           dialog.Ask    // the call the last permission prompt asked about, for the reason after it
	dockHints         []dialog.Hint // the keys of a docked component, shown on the top border
	dockTop           int           // how far pgup and pgdn moved a docked component from its cursor
	waitHints         []dialog.Hint // the question's keys, fitted to the top border
	quitAsked         time.Time     // when ctrl+d last said what quitting stops
	kitty             bool          // the terminal speaks the kitty keyboard protocol
	held              heldCommand   // sent once PiG takes input
	stepWaits         int           // the step to another model that waits for the list
	animating         bool          // the frame ticker runs
	animDone          chan struct{} // closed on Close to end the ticker
}

func newSession(env fe.Env) *session {
	s := &session{
		env: env, columns: env.Columns, rows: defaultRows,
		animDone: make(chan struct{}), liveWake: make(chan struct{}, 1),
	}
	s.pick = 0 // deterministic placeholder; tests and goldens stay stable
	s.refreshSize()

	if env.Out != nil {
		var colored bool

		s.env.Out, colored = style.Screen(env.Out, env.Getenv)
		s.colorless = !colored
		_, _ = io.WriteString(env.Out, enterScreen) // writes to a [strings.Builder] cannot fail
	}

	modellist.Follow()

	s.stopResize = s.watchResize()
	s.stopLive = s.watchLive()

	return s
}

func (s *session) InputReady() {}

func (s *session) Columns() (main, dock int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.refreshSize()

	geo, _ := s.frame()

	return geo.Chat.W, s.vgeo.composer.W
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

	if frame.Theme != nil && !s.colorless {
		s.palette = style.Resolve(frame.Theme)
		s.chat.SetTheme(frame.Theme)
		s.theme = frame.Theme
	}

	for _, op := range frame.Ops {
		switch op.Region {
		case fe.RegionMain:
			s.surfaceNotice(op)
			s.chat.Apply(op)
		case fe.RegionDock:
			s.dock.apply(asCompletion(op))
		case fe.RegionOverlay:
			s.overlay.apply(op)
		default:
		}
	}

	s.adoptNative()
	s.adoptReport()
	s.sendHeld()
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
