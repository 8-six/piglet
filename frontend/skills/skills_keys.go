package skills

import (
	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keys"
)

// Key is what a key press does in the skill viewer.
type Key int

// The keys the viewer takes.
const (
	KeyNone Key = iota // taken, with no effect (a release, an unknown key)
	KeyClose
	KeyUp
	KeyDown
	KeyPageUp
	KeyPageDown
	KeyTop
	KeyBottom
)

// KeyOf reads input as a key for the viewer, through the same decoder and keymap as every overlay, plus j, k, space, g,
// G and q for reading. taken is false for what must reach PiG: terminal replies (`CSI ?`, OSC, DCS) and ctrl+c. Every
// other key is taken, so nothing types into the editor under the viewer.
func KeyOf(input string) (key Key, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return KeyNone, false
	}

	if k.Plain() {
		return readingKeys[k.Text], true
	}

	return viewKeys[dialog.Bind(k)], true
}

//nolint:gochecknoglobals // key tables
var (
	viewKeys = map[dialog.Command]Key{
		dialog.CmdClose: KeyClose, dialog.CmdUp: KeyUp, dialog.CmdDown: KeyDown, dialog.CmdPageUp: KeyPageUp,
		dialog.CmdPageDown: KeyPageDown, dialog.CmdTop: KeyTop, dialog.CmdBottom: KeyBottom,
	}
	readingKeys = map[string]Key{"q": KeyClose, "k": KeyUp, "j": KeyDown, " ": KeyPageDown, "g": KeyTop, "G": KeyBottom}
)
