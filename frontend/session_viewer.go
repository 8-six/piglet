package frontend

import (
	"fmt"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/sidebar"
	"github.com/8-six/pig-crush/frontend/skills"
)

// viewerKind is the full-screen viewer the session shows over the chat.
type viewerKind int

// The viewers, viewerNone while the chat shows.
const (
	viewerNone viewerKind = iota
	viewerSkill
	viewerKeys
	viewerContext
	viewerQuota
	viewerCheckpoints
	viewerAgents
	viewerPruned
	viewerTodo
	viewerSessions
	viewerReport
)

// viewer is what the session needs of a full-screen viewer: its keys, how it scrolls, how it draws, and its clicks.
// Keys is nil for the viewers that share the scrolling keys; Click is nil for the viewers whose rows take no clicks.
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
	case viewerSkill:
		return viewer{Scroll: &s.skill, Render: func() dialog.Block {
			return s.skill.Render(s.palette, &s.md, s.theme, s.dialogArea())
		}}, true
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
	case viewerCheckpoints:
		return viewer{
			Keys: s.checkpointsInput, Scroll: &s.checkpoints, Click: s.checkpointsClick,
			Render: func() dialog.Block {
				s.syncCheckpoints()

				return s.checkpoints.Render(s.palette, s.dialogArea(), hot())
			},
		}, true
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

// openSkill reads the skill's SKILL.md and shows it in the viewer; it reports whether the screen changed. A skill with
// no readable file shows a toast instead.
func (s *session) openSkill(skill sidebar.Skill) {
	src, err := skills.Read(skill.Path)
	if err != nil {
		s.showLevelToast(fmt.Sprintf("Cannot open skill %s: %v", skill.Name, err), fe.ToastError)

		return
	}

	fields, body := skills.Parse(src)
	s.skill.Open(skill.Name, fields, body)
	s.viewer = viewerSkill
	s.clearHover()
	s.mouse.clearSelection()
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

// viewerInput handles a key while a viewer is open and reports whether it took it. A viewer with keys of its own takes
// them; the others share the scrolling keys.
func (s *session) viewerInput(input string) bool {
	if v, ok := s.viewerOf(s.viewer); ok && v.Keys != nil {
		return v.Keys(input)
	}

	key, taken := skills.KeyOf(input)
	if taken {
		s.skillKey(key)
	}

	return taken
}

// skillKey acts on a key while the viewer is open.
func (s *session) skillKey(key skills.Key) {
	switch key { //nolint:exhaustive // KeyNone does nothing
	case skills.KeyClose:
		s.closeViewer()
	case skills.KeyUp:
		s.scroller().Scroll(-1)
	case skills.KeyDown:
		s.scroller().Scroll(1)
	case skills.KeyPageUp:
		s.scroller().Page(-1)
	case skills.KeyPageDown:
		s.scroller().Page(1)
	case skills.KeyTop:
		s.scroller().Top()
	case skills.KeyBottom:
		s.scroller().Bottom()
	default:
		return
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one
}

// scroller is the open viewer, which scrolls the same way whichever it is; the skill viewer while none is open.
func (s *session) scroller() scroller {
	if v, ok := s.viewerOf(s.viewer); ok {
		return v.Scroll
	}

	return &s.skill
}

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
