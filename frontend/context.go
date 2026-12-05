package frontend

import (
	"strconv"

	"github.com/8-six/pig-crush/frontend/contextdata"
	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/mouse"
	"github.com/8-six/pig-crush/frontend/sidebar"
)

// refreshCommand asks the crush extension to rewrite the live file's context breakdown; it has no output.
const refreshCommand = "/crush-context-refresh"

// contextData is the breakdown the live file carries, empty before the extension wrote one.
func contextData(live sidebar.Live) contextdata.Data {
	if live.Context == nil {
		return contextdata.Data{}
	}

	return *live.Context
}

// openContext shows the Context overlay and asks for fresh figures.
func (s *session) openContext() {
	s.ctx.Data, s.ctx.Grid = contextData(s.live.state), s.live.cfg.Grid()
	s.ctx.Open()
	s.ctxOpen = true
	s.clearHover()
	s.mouse.clearSelection()
	s.refreshContext()
}

// refreshContext sends the refresh command when PiG takes input; otherwise the file's own refresh on turn end stands.
func (s *session) refreshContext() {
	if ed, ok := editorNode(s.dock); ok && ed.Sendable && s.env.Send != nil {
		s.env.Send(refreshCommand)
	}
}

// contextInput handles a key while the Context overlay is open and reports whether it took it.
func (s *session) contextInput(input string) bool {
	if dialog.OpensContext(input) {
		s.closeSkill()
		_ = s.paint()

		return true
	}

	act, taken := s.ctx.Key(input)
	if !taken {
		return false
	}

	switch act { //nolint:exhaustive // ContextNone does nothing
	case dialog.ContextClose:
		s.closeSkill()
	case dialog.ContextCopy:
		copyText(s.env.Out, s.ctx.ContextText())
		s.showToast("Copied context to clipboard")
	case dialog.ContextRefresh:
		s.refreshContext()
	default:
	}

	s.mouse.clearSelection()
	_ = s.paint()

	return true
}

// contextClick opens the preview of the clicked category.
func (s *session) contextClick(at mouse.Point) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil || s.ctx.Preview {
		return false
	}

	s.ctx.Choose(index)

	return true
}

// hotIndex is the number the hovered target of kind names, -1 when none is hovered or it is not a number.
func (s *session) hotIndex(kind string) int {
	index, err := strconv.Atoi(s.hot.HoverOf(kind))
	if err != nil {
		return -1
	}

	return index
}
