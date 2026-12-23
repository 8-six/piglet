package frontend

import (
	"strconv"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/ctxwindow"
	"github.com/8-six/piglin/frontend/keybinds"
	"github.com/8-six/piglin/frontend/style"
)

// contextData is the breakdown the live state carries, empty before the extension wrote one.
func contextData(live corestate.Live) ctxwindow.Data {
	if live.Context == nil {
		return ctxwindow.Data{}
	}

	return *live.Context
}

// contextTarget names the hot target of the box's context chip.
const contextTarget = "chip"

// syncContext gives the overlay the live state's figures and the clock its cache age is counted against.
func (s *session) syncContext() {
	s.ctx.Data, s.ctx.Grid = contextData(s.live.state).Known(), s.live.cfg.Grid()
	s.ctx.Data.Model = s.modelName(s.ctx.Data.Model)
	s.ctx.Prune, s.ctx.Now = s.live.state.Prune, time.Now()
	s.syncQuota()
	s.ctx.Quota = s.quota
}

// openContext shows the Context overlay.
func (s *session) openContext() {
	s.refreshLive()
	s.syncContext()
	s.ctx.Open()
	s.viewer = viewerContext
	s.clearHover()
	s.mouse.clearSelection()
}

// openPruning shows the Context overlay scrolled to its Pruning section.
func (s *session) openPruning() {
	s.openContext()
	s.ctx.ShowPruning()
}

// contextInput handles a key while the Context overlay is open and reports whether it took it.
func (s *session) contextInput(input string) bool {
	if keybinds.OpensContext(input) {
		s.closeViewer()
		_ = s.paint() // a failed repaint is retried by the next one

		return true
	}

	act, taken := s.ctx.Key(input)
	if !taken {
		return false
	}

	switch act { //nolint:exhaustive // ContextNone does nothing
	case ctxwindow.Close:
		hidden := s.hidesReport(s.reportOverlay)
		s.closeViewer()

		if hidden {
			_ = s.paint() // a failed repaint is retried by the next one

			return false
		}
	case ctxwindow.Copy:
		copyText(s.env.Out, s.ctx.Text())
	case ctxwindow.OpenItem:
		s.openContextItem()
	default: // ContextRefresh repaints, and the frame reads the live state again
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// itemReadLimit is the most of an item's text the reading page shows, in bytes; a longer one is cut with a note.
const itemReadLimit = 1 << 20

// contextClick opens the preview of the clicked category, or on the preview the reading page of the clicked item.
func (s *session) contextClick(at mousePoint) bool {
	index, err := strconv.Atoi(s.hotName(at, kindRow))
	if err != nil || s.ctx.Reading() {
		return false
	}

	if !s.ctx.Previewing() {
		s.ctx.Click(index)

		return true
	}

	if s.ctx.ClickItem(index) {
		s.openContextItem()
	}

	return true
}

// openContextItem opens the reading page of the focused preview item, or says that it has no text.
func (s *session) openContextItem() {
	text, ok := corestate.Text(s.live.sessionFile, s.ctx.TextID())
	if !ok {
		s.showLevelToast("No saved text for this item", fe.ToastWarning)

		return
	}

	s.ctx.ShowItem(cutItem(text))
}

// cutItem cuts a text at itemReadLimit.
func cutItem(text string) string {
	if len(text) <= itemReadLimit {
		return text
	}

	return text[:itemReadLimit] + "\n" + style.Ellipsis + " (cut at 1 MiB)"
}
