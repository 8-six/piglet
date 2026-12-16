package frontend

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/ctxwindow"
	"github.com/8-six/pig-crush/frontend/keybinds"
	"github.com/8-six/pig-crush/frontend/sidebar"
	"github.com/8-six/pig-crush/frontend/style"
)

// contextData is the breakdown the live file carries, empty before the extension wrote one.
func contextData(live sidebar.Live) ctxwindow.Data {
	if live.Context == nil {
		return ctxwindow.Data{}
	}

	return *live.Context
}

// syncContext gives the overlay the live file's figures and the clock its cache age is counted against.
func (s *session) syncContext() {
	s.ctx.Data, s.ctx.Grid = contextData(s.live.state), s.live.cfg.Grid()
	s.ctx.Prune, s.ctx.Now = s.live.state.Prune, time.Now()
}

// contextTarget names the hot target of the help row's context chip.
const contextTarget = "chip"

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
		report := s.hidesReport(s.reportOverlay)
		s.closeViewer()

		if report {
			_ = s.paint() // a failed repaint is retried by the next one

			return false
		}
	case ctxwindow.Copy:
		copyText(s.env.Out, s.ctx.Text())
		s.showToast("Copied context to clipboard")
	case ctxwindow.OpenItem:
		s.openContextItem()
	default: // ContextRefresh repaints, and the frame reads the live file again
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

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

// itemReadLimit is the most of an item's file the reading page shows, in bytes; a longer file is cut with a note.
const itemReadLimit = 1 << 20

// openContextItem reads the focused preview item's file and opens its reading page, or says why it cannot.
func (s *session) openContextItem() {
	path, ok := s.ctx.ItemPath()
	if !ok {
		s.showLevelToast("No saved text for this item", fe.ToastWarning)

		return
	}

	text, err := readItem(path)
	if err != nil {
		s.showLevelToast("Cannot read the item: "+err.Error(), fe.ToastError)

		return
	}

	s.ctx.ShowItem(text)
}

// readItem is the text of an item's file, cut at itemReadLimit.
func readItem(path string) (string, error) {
	f, err := os.Open(path) //nolint:gosec // the path comes from our own extension's report
	if err != nil {
		return "", fmt.Errorf("open %s: %w", filepath.Base(path), err)
	}
	defer func() { _ = f.Close() }()

	data, err := io.ReadAll(io.LimitReader(f, itemReadLimit+1))
	if err != nil {
		return "", fmt.Errorf("read %s: %w", filepath.Base(path), err)
	}

	if len(data) > itemReadLimit {
		return string(data[:itemReadLimit]) + "\n" + style.Ellipsis + " (cut at 1 MiB)", nil
	}

	return string(data), nil
}

// hotIndex is the number the hovered dialog row names, -1 when none is hovered or it is not a number.
func (s *session) hotIndex() int {
	index, err := strconv.Atoi(s.hot.HoverOf(kindRow))
	if err != nil {
		return -1
	}

	return index
}
