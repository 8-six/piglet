package dialog

import "github.com/8-six/pig-crush/frontend/keys"

// Command is what a key does in every overlay the frontend drives: the one keymap of pickers, settings and viewers.
type Command int

// The commands of Bind.
const (
	CmdNone Command = iota
	CmdUp
	CmdDown
	CmdPageUp
	CmdPageDown
	CmdTop
	CmdBottom
	CmdSelect
	CmdClose
	CmdNextTab
	CmdPrevTab
	CmdLeft
	CmdRight
)

//nolint:gochecknoglobals // the keymap
var bindings = map[keys.Name]Command{
	keys.Up: CmdUp, keys.Down: CmdDown, keys.PageUp: CmdPageUp, keys.PageDown: CmdPageDown,
	keys.Home: CmdTop, keys.End: CmdBottom, keys.Enter: CmdSelect, keys.Escape: CmdClose,
	keys.Left: CmdLeft, keys.Right: CmdRight,
}

// Bind is the command of a key press, CmdNone for text and every key no overlay binds. ctrl+n stays with PiG; ctrl+p
// opens the commands overlay before a key gets here.
func Bind(k keys.Key) Command {
	if k.Release {
		return CmdNone
	}

	if k.Name == keys.Tab {
		if k.Shift {
			return CmdPrevTab
		}

		return CmdNextTab
	}

	return bindings[k.Name]
}

// readingCommands are the reading keys every viewer has, as the commands they stand for.
//
//nolint:gochecknoglobals // key table
var readingCommands = map[string]Command{"j": CmdDown, "k": CmdUp, "g": CmdTop, "G": CmdBottom}

// ReadingCommand is the command of a reading key every viewer has (j, k, g, G), CmdNone for any other.
func ReadingCommand(text string) Command { return readingCommands[text] }

// BoundKeys is every key the one keymap binds, so a table of documented keys can be checked against it.
func BoundKeys() []keys.Name {
	names := make([]keys.Name, 0, len(bindings))
	for name := range bindings {
		names = append(names, name)
	}

	return names
}
