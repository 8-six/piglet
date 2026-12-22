package frontend

import (
	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keys"
)

// viewerKind is the full-screen viewer the session shows over the chat.
type viewerKind int

// The viewers, viewerNone while the chat shows.
const (
	viewerNone viewerKind = iota
	viewerKeys
	viewerContext
	viewerQuota
	viewerAgents
	viewerPruned
	viewerTodo
	viewerSessions
	viewerReport
)

// viewer is what the session needs of a full-screen viewer: its keys, how it scrolls, how it draws, and its clicks.
type viewer struct {
	Keys   func(input string) bool
	Scroll scroller
	Render func() dialog.Block
	Click  func(at mousePoint) bool
}

// scroller is how every viewer scrolls.
type scroller interface {
	Scroll(delta int)
	Page(pages int)
	Top()
	Bottom()
}

// viewerOf is the registry of viewers: the one place a new overlay is added. viewerNone has no entry.
func (s *session) viewerOf(kind viewerKind) (viewer, bool) {
	hot := s.hotIndex

	switch kind { //nolint:exhaustive // viewerNone, the default, has no viewer
	case viewerKeys:
		return viewer{Scroll: &s.keysView, Render: func() dialog.Block {
			return s.keysView.Render(s.palette, s.dialogArea())
		}}, true
	case viewerContext:
		return viewer{Keys: s.contextInput, Scroll: &s.ctx, Click: s.contextClick, Render: func() dialog.Block {
			s.syncContext()

			return s.ctx.Render(s.palette, s.dialogArea(), hot())
		}}, true
	case viewerQuota:
		return viewer{Keys: s.quotaInput, Scroll: &s.quota, Click: s.quotaClick, Render: func() dialog.Block {
			s.syncQuota()

			return s.quota.Render(s.palette, s.dialogArea(), hot())
		}}, true
	case viewerAgents:
		return viewer{Keys: s.agentsInput, Scroll: &s.agents, Click: s.agentsClick, Render: func() dialog.Block {
			s.syncAgents()

			return s.agents.Render(s.palette, s.dialogArea(), hot())
		}}, true
	case viewerPruned:
		return viewer{Keys: s.prunedInput, Scroll: &s.pruned, Click: s.prunedClick, Render: func() dialog.Block {
			s.syncPruned()

			return s.pruned.Render(s.palette, s.dialogArea(), hot())
		}}, true
	case viewerTodo:
		return viewer{Keys: s.todoInput, Scroll: &s.todos, Render: func() dialog.Block {
			s.todos.Tasks = s.live.state.Tasks

			return s.todos.Render(s.palette, s.dialogArea())
		}}, true
	case viewerSessions:
		return s.sessionsViewer(), true
	case viewerReport:
		return viewer{Keys: s.reportInput, Scroll: &s.reportView, Render: func() dialog.Block {
			s.syncReport()

			return s.reportView.Render(s.palette, s.dialogArea())
		}}, true
	default:
		return viewer{}, false
	}
}

// takesClicks reports whether the open viewer's rows take clicks: a click outside it closes it, a click inside goes to
// it.
func (s *session) takesClicks() bool {
	v, ok := s.viewerOf(s.viewer)

	return ok && v.Click != nil
}

// openKeybinds shows the keybinds overlay.
func (s *session) openKeybinds() {
	s.keysView.Open()
	s.viewer = viewerKeys
	s.clearHover()
	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one
}

// closeViewer hides the open viewer, whichever it is, and reports whether one was open.
func (s *session) closeViewer() bool {
	was := s.viewerOpen()
	s.viewer = viewerNone
	s.clearHover()
	s.mouse.clearSelection()

	return was
}

// viewerInput handles a key while a viewer is open and reports whether it took it: the viewer's own keys, or the
// overlays' keymap plus j, k, space, g, G and q for reading.
func (s *session) viewerInput(input string) bool {
	if v, ok := s.viewerOf(s.viewer); ok && v.Keys != nil {
		return v.Keys(input)
	}

	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return false
	}

	cmd := dialog.Bind(k)
	if k.Plain() {
		cmd = readingKeys[k.Text]
	}

	s.viewerCommand(cmd)

	return true
}

// viewerCommand closes or scrolls the open viewer; any other command, a release or an unknown key, does nothing.
func (s *session) viewerCommand(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // the other commands do nothing in a viewer
	case dialog.CmdClose:
		s.closeViewer()
	case dialog.CmdUp:
		s.scroller().Scroll(-1)
	case dialog.CmdDown:
		s.scroller().Scroll(1)
	case dialog.CmdPageUp:
		s.scroller().Page(-1)
	case dialog.CmdPageDown:
		s.scroller().Page(1)
	case dialog.CmdTop:
		s.scroller().Top()
	case dialog.CmdBottom:
		s.scroller().Bottom()
	default:
		return
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one
}

// readingKeys are the letters a viewer takes for reading.
//
//nolint:gochecknoglobals // key table
var readingKeys = map[string]dialog.Command{
	"q": dialog.CmdClose, "k": dialog.CmdUp, "j": dialog.CmdDown, " ": dialog.CmdPageDown,
	"g": dialog.CmdTop, "G": dialog.CmdBottom,
}

// scroller is the open viewer, which scrolls the same way whichever it is; a viewer that does not scroll while none
// is open.
//
//nolint:ireturn // the open overlay picks the implementation
func (s *session) scroller() scroller {
	if v, ok := s.viewerOf(s.viewer); ok && v.Scroll != nil {
		return v.Scroll
	}

	return stillView{}
}

// stillView is a viewer that does not scroll.
type stillView struct{}

func (stillView) Scroll(int) {}

func (stillView) Page(int) {}

func (stillView) Top() {}

func (stillView) Bottom() {}

// putViewer draws the open full-size viewer over the grid, and reports whether there was one.
func (s *session) putViewer(grid [][]segment) bool {
	v, ok := s.viewerOf(s.viewer)
	if !ok {
		return false
	}

	s.putBlocks(grid, []dialog.Block{v.Render()})

	return true
}

// viewerClick closes the open viewer on a click outside it, and passes a click inside to it.
func (s *session) viewerClick(p pane, at mousePoint) bool {
	if p.id.kind != paneModal {
		return s.closeViewerAndOverlay()
	}

	if v, ok := s.viewerOf(s.viewer); ok && v.Click != nil {
		return v.Click(at)
	}

	return false
}

// viewerOpen reports whether a viewer shows over the chat.
func (s *session) viewerOpen() bool {
	return s.viewer != viewerNone
}
