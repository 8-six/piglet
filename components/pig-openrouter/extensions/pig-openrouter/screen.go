package pigopenrouter

import (
	"slices"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/page"
)

// screen is the page as an overlay of PiG.
type screen struct {
	page *page.Page
	// attach is told how to redraw the screen, and nil when it closes.
	attach func(redraw func())
}

// Render draws the page at width.
func (s *screen) Render(width int) []string { return s.page.Render(width) }

// HandleInput applies a key.
func (s *screen) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	key, typed := keyOf(data)

	return sdk.RemoteComponentResult{Done: s.page.Press(key, typed)}, nil
}

// HandleMouse clicks and scrolls.
func (s *screen) HandleMouse(event sdk.MouseEvent) (sdk.RemoteComponentResult, error) {
	switch {
	case event.Type == sdk.MouseClick && event.Button == sdk.MouseButtonLeft:
		return sdk.RemoteComponentResult{Done: s.page.Click(event.Y, event.X, max(event.ClickCount, 1))}, nil
	case event.Type == sdk.MouseWheel:
		s.page.Wheel(event.WheelDelta)
	default:
	}

	return sdk.RemoteComponentResult{}, nil
}

// SetInvalidate takes the callback that redraws the screen, nil when it closes.
func (s *screen) SetInvalidate(redraw func()) { s.attach(redraw) }

// keyNames maps what the terminal sends to a key of the page.
//
//nolint:gochecknoglobals // a fixed table
var keyNames = []struct {
	key     page.Key
	matches []string
}{
	{page.Up, []string{tui.Key.Up}},
	{page.Down, []string{tui.Key.Down}},
	{page.Left, []string{tui.Key.Left, tui.Key.Shift(tui.Key.Tab)}},
	{page.Right, []string{tui.Key.Right, tui.Key.Tab}},
	{page.Home, []string{tui.Key.Home}},
	{page.End, []string{tui.Key.End}},
	{page.PageUp, []string{tui.Key.PageUp}},
	{page.PageDown, []string{tui.Key.PageDown}},
	{page.Enter, []string{tui.Key.Enter}},
	{page.Backspace, []string{tui.Key.Backspace}},
	{page.Delete, []string{tui.Key.Delete}},
	{page.Escape, []string{tui.Key.Escape, tui.Key.Ctrl("c")}},
}

// keyOf names terminal input for the page; printable text comes back as [page.Text] with the text.
func keyOf(data string) (page.Key, string) {
	for _, name := range keyNames {
		if slices.ContainsFunc(name.matches, func(id string) bool { return tui.MatchesKey(data, id) }) {
			return name.key, ""
		}
	}

	if tui.MatchesKey(data, tui.Key.Space) {
		return page.Text, " "
	}

	if data != "" && data[0] >= ' ' && data[0] != 0x7f {
		return page.Text, data
	}

	return page.None, ""
}
