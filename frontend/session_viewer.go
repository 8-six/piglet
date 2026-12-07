package frontend

import (
	"fmt"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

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
)

// takesClicks reports a viewer whose rows take clicks: a click outside it closes it, a click inside goes to it.
func (v viewerKind) takesClicks() bool {
	switch v {
	case viewerQuota, viewerCheckpoints, viewerAgents, viewerContext, viewerPruned:
		return true
	case viewerNone, viewerSkill, viewerKeys, viewerTodo:
		return false
	}

	return false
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
	_ = s.paint()
}

// closeViewer hides the open viewer, whichever it is, and reports whether one was open.
func (s *session) closeViewer() bool {
	was := s.viewerOpen()
	s.viewer = viewerNone
	s.clearHover()
	s.mouse.clearSelection()

	return was
}

// viewerInput handles a key while a viewer is open and reports whether it took it. The Context, Quota, Checkpoints and
// Agents overlays have their own keys; the skill and keybinds viewers share the scrolling keys.
func (s *session) viewerInput(input string) bool {
	switch s.viewer { //nolint:exhaustive // default covers the scrolling viewers
	case viewerContext:
		return s.contextInput(input)
	case viewerQuota:
		return s.quotaInput(input)
	case viewerCheckpoints:
		return s.checkpointsInput(input)
	case viewerAgents:
		return s.agentsInput(input)
	case viewerPruned:
		return s.prunedInput(input)
	case viewerTodo:
		return s.todoInput(input)
	default: // the skill and keybinds viewers share the scrolling keys below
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
	_ = s.paint()
}

// scroller is the open viewer, which scrolls the same way whichever it is; the skill viewer while none is open.
func (s *session) scroller() interface {
	Scroll(delta int)
	Page(pages int)
	Top()
	Bottom()
} {
	switch s.viewer {
	case viewerContext:
		return &s.ctx
	case viewerQuota:
		return &s.quota
	case viewerCheckpoints:
		return &s.checkpoints
	case viewerAgents:
		return &s.agents
	case viewerPruned:
		return &s.pruned
	case viewerTodo:
		return &s.todos
	case viewerKeys:
		return &s.keysView
	case viewerNone, viewerSkill:
		return &s.skill
	}

	return &s.skill
}

// putViewer draws the open full-size viewer (keybinds, Context, Quota, Checkpoints or skill) over the grid, and reports
// whether there was one.
func (s *session) putViewer(grid [][]segment) bool {
	var block dialog.Block

	switch s.viewer { //nolint:exhaustive // default is viewerNone
	case viewerKeys:
		block = s.keysView.Render(s.palette, s.columns, s.rows)
	case viewerContext:
		s.syncContext()
		block = s.ctx.Render(s.palette, s.columns, s.rows, s.hotIndex())
	case viewerQuota:
		s.syncQuota()
		block = s.quota.Render(s.palette, s.columns, s.rows, s.hotIndex())
	case viewerCheckpoints:
		s.syncCheckpoints()
		block = s.checkpoints.Render(s.palette, s.columns, s.rows, s.hotIndex())
	case viewerAgents:
		s.syncAgents()
		block = s.agents.Render(s.palette, s.columns, s.rows, s.hotIndex())
	case viewerPruned:
		s.syncPruned()
		block = s.pruned.Render(s.palette, s.columns, s.rows, s.hotIndex())
	case viewerTodo:
		s.todos.Tasks = s.live.state.Tasks
		block = s.todos.Render(s.palette, s.columns, s.rows)
	case viewerSkill:
		block = s.skill.Render(s.palette, &s.md, s.theme, s.columns, s.rows)
	default: // viewerNone
		return false
	}

	s.putBlocks(grid, []dialog.Block{block})

	return true
}

// viewerClick closes the Quota, Checkpoints, Agents or Context overlay on a click outside it, and passes a click inside
// to it.
func (s *session) viewerClick(p pane, at mousePoint) bool {
	if p.id.kind != paneModal {
		return s.closeViewer()
	}

	switch s.viewer { //nolint:exhaustive // default covers the viewers without clicks
	case viewerQuota:
		return s.quotaClick(at)
	case viewerCheckpoints:
		return s.checkpointsClick(at)
	case viewerAgents:
		return s.agentsClick(at)
	case viewerPruned:
		return s.prunedClick(at)
	case viewerContext:
		return s.contextClick(at)
	default: // the skill and keybinds viewers take no clicks
		return false
	}
}

// viewerOpen reports whether the skill viewer, the keybinds overlay or the Context overlay shows; they scroll alike.
func (s *session) viewerOpen() bool {
	return s.viewer != viewerNone
}
