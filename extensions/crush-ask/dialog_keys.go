package crushask

import (
	"slices"

	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
)

// key is a key the screen acts on.
type key int

const (
	keyNone key = iota
	keyUp
	keyDown
	keyLeft
	keyRight
	keySpace
	keyEnter
	keyBackspace
	keyEscape
	keyText
)

// keyNames maps what the terminal sends to a model key, one list of matchers per key.
//
//nolint:gochecknoglobals // read-only table
var keyNames = []struct {
	key     key
	matches []string
}{
	{keyUp, []string{tui.Key.Up}},
	{keyDown, []string{tui.Key.Down}},
	{keyLeft, []string{tui.Key.Left, tui.Key.Shift(tui.Key.Tab)}},
	{keyRight, []string{tui.Key.Right, tui.Key.Tab}},
	{keySpace, []string{tui.Key.Space}},
	{keyEnter, []string{tui.Key.Enter}},
	{keyBackspace, []string{tui.Key.Backspace}},
	{keyEscape, []string{tui.Key.Escape, tui.Key.Ctrl("c")}},
}

// keyOf names terminal input for the model; printable text comes back as keyText with the text. Mouse reports are
// ignored: the frontend swallows them before they reach an overlay.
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
