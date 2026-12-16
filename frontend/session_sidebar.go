package frontend

import (
	"time"

	"github.com/8-six/pig-crush/frontend/keybinds"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/layout"
)

// sidebarKey handles the sidebar focus toggle and the focused sidebar's keys; it reports whether it took the key.
func (s *session) sidebarKey(input string) bool {
	if keybinds.TogglesSidebar(input) {
		s.toggleSidebarFocus()

		return true
	}

	return s.sidebarFocused && s.sidebarFocusKey(input)
}

// toggleSidebarFocus turns the sidebar's focus mode on or off when the sidebar shows.
func (s *session) toggleSidebarFocus() {
	if !s.sidebarShown() {
		return
	}

	s.sidebarFocused = !s.sidebarFocused
	_ = s.paint() // a failed repaint is retried by the next one
}

// sidebarShown reports whether the layout draws the sidebar.
func (s *session) sidebarShown() bool {
	return !layout.ComputeFor(s.columns, s.rows, 0, s.sidebarWidth()).Compact
}

// sidebarFocusKey handles a key while the sidebar has focus. It reports whether the key was taken; an unhandled key
// leaves focus and goes on to the rest of the frontend.
func (s *session) sidebarFocusKey(input string) bool {
	key, ok := keys.Parse(input)
	if !ok {
		return false
	}

	if key.Release {
		return true
	}

	if key.Name == keys.Escape || (key.Plain() && key.Text == "q") {
		s.leaveSidebarFocus()

		return true
	}

	if !s.scrollSidebarKey(key) {
		s.leaveSidebarFocus()

		return false
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// sidebarScroll is what a key does to the focused sidebar.
type sidebarScroll int

const (
	sidebarUp sidebarScroll = iota + 1
	sidebarDown
	sidebarPageUp
	sidebarPageDown
	sidebarTop
	sidebarBottom
)

//nolint:gochecknoglobals // fixed key tables
var (
	sidebarNamedKeys = map[keys.Name]sidebarScroll{
		keys.Up: sidebarUp, keys.Down: sidebarDown, keys.PageUp: sidebarPageUp, keys.PageDown: sidebarPageDown,
		keys.Home: sidebarTop, keys.End: sidebarBottom,
	}
	sidebarTextKeys = map[string]sidebarScroll{
		"k": sidebarUp, "j": sidebarDown, " ": sidebarPageDown, "g": sidebarTop, "G": sidebarBottom,
	}
)

// scrollSidebarKey applies a scroll key to the sidebar and reports whether it was one.
func (s *session) scrollSidebarKey(key keys.Key) bool {
	action := sidebarNamedKeys[key.Name]
	if key.Plain() {
		action = sidebarTextKeys[key.Text]
	}

	now := time.Now()

	switch action {
	case sidebarUp:
		s.bar.Scroll(-1, now)
	case sidebarDown:
		s.bar.Scroll(1, now)
	case sidebarPageUp:
		s.bar.Page(-1, now)
	case sidebarPageDown:
		s.bar.Page(1, now)
	case sidebarTop:
		s.bar.Top(now)
	case sidebarBottom:
		s.bar.Bottom(now)
	default:
		return false
	}

	return true
}

// leaveSidebarFocus leaves the sidebar's focus mode and repaints to hide its scrollbar.
func (s *session) leaveSidebarFocus() {
	if !s.sidebarFocused {
		return
	}

	s.sidebarFocused = false
	_ = s.paint() // a failed repaint is retried by the next one
}

// blurSidebarOutside leaves sidebar focus on a press outside the sidebar.
func (s *session) blurSidebarOutside(p pane) {
	if p.id.kind != paneSidebar {
		s.leaveSidebarFocus()
	}
}
