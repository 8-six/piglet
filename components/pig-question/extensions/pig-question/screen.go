package pigquestion

import (
	"slices"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"
)

// key is a key the screen acts on.
type key int

const (
	keyNone key = iota
	keyUp
	keyDown
	keyLeft
	keyRight
	keyHome
	keyEnd
	keySpace
	keyEnter
	keyBackspace
	keyEscape
	keyText
)

// keyNames maps what the terminal sends to a model key, one list of matchers per key.
var keyNames = []struct { //nolint:gochecknoglobals // read-only table
	key     key
	matches []string
}{
	{keyUp, []string{tui.Key.Up}},
	{keyDown, []string{tui.Key.Down}},
	{keyLeft, []string{tui.Key.Left, tui.Key.Shift(tui.Key.Tab)}},
	{keyRight, []string{tui.Key.Right, tui.Key.Tab}},
	{keyHome, []string{tui.Key.Home}},
	{keyEnd, []string{tui.Key.End}},
	{keySpace, []string{tui.Key.Space}},
	{keyEnter, []string{tui.Key.Enter}},
	{keyBackspace, []string{tui.Key.Backspace}},
	{keyEscape, []string{tui.Key.Escape, tui.Key.Ctrl("c")}},
}

// keyOf names terminal input for the model; printable text comes back as keyText with the text.
func keyOf(data string) (key, string) {
	for _, name := range keyNames {
		if slices.ContainsFunc(name.matches, func(id string) bool { return tui.MatchesKey(data, id) }) {
			return name.key, ""
		}
	}

	if data != "" && data[0] >= 0x20 && data[0] != 0x7f {
		return keyText, data
	}

	return keyNone, ""
}

// screen is the overlay component: it draws the model and feeds it keys.
type screen struct {
	paint paint
	model *model
}

// Render draws the dialog rows at width.
func (s *screen) Render(width int) []string { return s.model.view(s.paint, width) }

// HandleInput applies a key; the overlay closes once answered or dismissed.
func (s *screen) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	k, typed := keyOf(data)
	s.model.update(k, typed)

	return sdk.RemoteComponentResult{Done: s.model.done || s.model.cancelled}, nil
}

// HandleMouse handles the pointer over the dialog: press focuses, click chooses, wheel moves.
func (s *screen) HandleMouse(event sdk.MouseEvent) (sdk.RemoteComponentResult, error) {
	switch event.Type {
	case sdk.MousePress, sdk.MouseMove:
		s.model.press(event.Y, event.X)
	case sdk.MouseClick:
		if event.Button == sdk.MouseButtonLeft {
			s.model.click(event.Y, event.X)
		}
	case sdk.MouseWheel:
		s.model.wheel(event.WheelDelta)
	default:
	}

	return sdk.RemoteComponentResult{Done: s.model.done || s.model.cancelled}, nil
}
