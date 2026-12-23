package dialog

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/hints"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/style"
)

const (
	// KeyEnter is the footer name of the enter key.
	KeyEnter = "enter"
	// KeyPages is the footer name of the page keys.
	KeyPages = "pgup/pgdn"

	// KeySides is the footer name of the left and right keys.
	KeySides = style.ArrowLeft + "/" + style.Arrow
	// KeyArrows is the footer name of the up and down keys.
	KeyArrows = style.ArrowUp + "/" + style.ArrowDown

	// The words of every footer: the arrow keys choose, enter selects or says what it does, and esc closes the overlay,
	// goes back to the page before or cancels an edit.
	descClose  = "close"
	descChoose = "choose"

	keyEsc     = "esc"
	descScroll = "scroll"
)

// Hint is one key and what it does.
type Hint struct{ Key, Desc string }

// Hints shared by the overlays.
//
//nolint:gochecknoglobals // fixed hints
var (
	HintChoose = Hint{KeyArrows, descChoose}
	HintScroll = Hint{KeyArrows, descScroll}
	HintPages  = Hint{KeyPages, "page"}
	HintClose  = Hint{keyEsc, descClose}
	HintBack   = Hint{keyEsc, "back"}
	HintFold   = Hint{KeySides, "fold"}
	HintPin    = Hint{"p", "pin"}
	HintTabs   = Hint{"tab", "tabs"}
)

// HelpLine is the footer of every overlay. esc stays visible when narrow.
func HelpLine(palette style.Palette, list []Hint, width int) string {
	return helpLineWithKey(palette, list, width, "", "")
}

// HelpRows is HelpLine on two rows when one is too narrow for every key.
func HelpRows(palette style.Palette, list []Hint, width int) []string {
	whole, used := 0, 0

	for i, h := range list {
		used += ansi.StringWidth(h.Key+" "+h.Desc) + ansi.StringWidth(" "+style.Bullet+" ")
		if used <= width-padCells+ansi.StringWidth(" "+style.Bullet+" ") {
			whole = i + 1
		}
	}

	if whole == len(list) {
		return []string{HelpLine(palette, list, width)}
	}

	return []string{HelpLine(palette, list[:whole], width), HelpLine(palette, list[whole:], width)}
}

// helpLineWithKey is HelpLine with an optional key painted in token, used by the destructive confirm's yes key.
func helpLineWithKey(palette style.Palette, list []Hint, width int, key string, token style.Token) string {
	items := make([]hints.Item, len(list))

	for i, hint := range list {
		items[i] = hints.Item{Key: hint.Key, Desc: hint.Desc}
	}

	kept := hints.Fit(items, max(0, width-padCells), true)
	keyTokens := make([]style.Token, len(kept))

	for i, hint := range kept {
		if key != "" && hint.Key == key {
			keyTokens[i] = token
		}
	}

	return " " + hints.RenderTokens(palette, kept, keyTokens)
}

// Input is the text of an input row with its cursor and selection, in runes.
type Input struct {
	Text           string
	Cursor, Anchor int
}

// view draws the input, scrolled to keep the cursor visible.
func (in Input) view(palette style.Palette, width int) string {
	runes := []rune(in.Text)
	cursor := min(max(in.Cursor, 0), len(runes))
	from, to := min(in.Anchor, cursor), max(in.Anchor, cursor)

	// Cells left of the cursor must fit with the cursor cell itself.
	start := 0
	for start < cursor && ansi.StringWidth(string(runes[start:cursor]))+1 > width {
		start++
	}

	var out strings.Builder

	for i := start; i <= len(runes); i++ {
		cell := " "
		if i < len(runes) {
			cell = string(runes[i])
		}

		switch {
		case i == cursor && from == to:
			_, _ = out.WriteString(style.Reverse(cell)) // writes to a [strings.Builder] cannot fail
		case i >= from && i < to:
			// Writes to a [strings.Builder] cannot fail.
			_, _ = out.WriteString(palette.Fill(style.SelBg, style.SelFg, cell))
		case i < len(runes):
			_, _ = out.WriteString(palette.Fg(style.FgBase, cell)) // writes to a [strings.Builder] cannot fail
		default:
		}
	}

	return ansi.Truncate(out.String(), width, "")
}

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
	keys.Up: CmdUp, keys.Down: CmdDown, keys.PageUp: CmdPageUp, keys.PageDown: CmdPageDown, keys.Home: CmdTop,
	keys.End: CmdBottom, keys.Enter: CmdSelect, keys.Escape: CmdClose, keys.Left: CmdLeft, keys.Right: CmdRight,
}

// Bind is the command of a key press, CmdNone for text and every key no overlay binds.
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

// Reading keys of every viewer.
//
//nolint:gochecknoglobals // key table
var readingCommands = map[string]Command{"j": CmdDown, "k": CmdUp, "g": CmdTop, "G": CmdBottom}

// ReadingCommand is the command of a reading key every viewer has (j, k, g, G), CmdNone for any other.
func ReadingCommand(text string) Command { return readingCommands[text] }

// PageRows is how many rows a page move steps.
const PageRows = 10

// Step moves a selection. Up and down wrap; page moves stop; home and end jump.
func Step(total, at int, cmd Command) int {
	if total <= 0 {
		return -1
	}

	at = min(at, total-1)

	switch cmd { //nolint:exhaustive // only the moving commands lead anywhere
	case CmdTop:
		return 0
	case CmdBottom:
		return total - 1
	case CmdUp:
		if at < 0 {
			return total - 1
		}

		return (at - 1 + total) % total
	case CmdDown:
		return (at + 1) % total
	case CmdPageUp:
		return max(at-PageRows, 0)
	case CmdPageDown:
		return min(max(at, 0)+PageRows, total-1)
	default:
		return max(at, 0)
	}
}

// StepOver is [Step] skipping section headers, -1 when all are headers.
func StepOver(total, at int, cmd Command, header func(int) bool) int {
	at = Step(total, at, cmd)
	if at < 0 {
		return -1
	}

	step := 1
	if cmd == CmdUp || cmd == CmdPageUp || cmd == CmdBottom {
		step = -1
	}

	for checked := 0; header(at); checked++ {
		if checked == total {
			return -1
		}

		next := at + step
		if next < 0 && cmd != CmdUp {
			next = at + 1
		}

		at = (next + total) % total
	}

	return at
}
