// Package report is the /tools, /cost and /prompts report screens and the data the crush extension publishes for them
// in the live file.
//
// Each screen is a scrolled page in the shared dialog frame, with one cell of padding and the shared footer; the
// extension opens a bare report overlay and the frontend replaces it with this viewer.
package report

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/style"
)

// Titles of the report screens, as the extension's overlay names them.
const (
	TitleTools   = "Tools"
	TitleCost    = "Cost"
	TitlePrompts = "Prompts"
)

const (
	pad      = 1
	barCells = 1
)

// View is one report screen: the Tools, Cost or Prompts page. The zero value is ready; data is set before Render and
// Open resets the scroll.
type View struct {
	dialog.Pane

	Title  string
	Tools  []Tool
	Cost   *Cost
	Prompt string
}

// Open switches to title and scrolls to the top.
func (v *View) Open(title string) {
	*v = View{Title: title, Tools: v.Tools, Cost: v.Cost, Prompt: v.Prompt}
}

//nolint:gochecknoglobals // fixed hints and key table
var (
	viewHints = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintClose}
	plainKeys = map[string]dialog.Command{
		"j": dialog.CmdDown, "k": dialog.CmdUp, "g": dialog.CmdTop, "G": dialog.CmdBottom, " ": dialog.CmdPageDown,
	}
)

// Key handles one key press and reports whether it closes the screen; taken is false for what must reach PiG: terminal
// replies and ctrl+c. Escape, enter and q close, as the extension's report screen does.
func (v *View) Key(input string) (closes, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return false, false
	}

	if k.Release {
		return false, true
	}

	cmd := dialog.Bind(k)
	if cmd == dialog.CmdClose || cmd == dialog.CmdSelect {
		return true, true
	}

	if k.Plain() {
		if k.Text == "q" {
			return true, true
		}

		if mapped, ok := plainKeys[k.Text]; ok {
			cmd = mapped
		}
	}

	v.move(cmd)

	return false, true
}

// Render draws the screen centred in area, as tall as the body needs.
func (v *View) Render(palette style.Palette, area dialog.Area) dialog.Block {
	width, height := dialog.Size(area)
	text := max(1, width-dialog.BorderCells-pad*2-barCells)

	var lines []string

	switch v.Title {
	case TitleTools:
		lines = toolsLines(palette, v.Tools, text)
	case TitleCost:
		lines = costLines(palette, v.Cost, text)
	case TitlePrompts:
		lines = promptLines(palette, v.Prompt, text)
	default:
	}

	v.Fit(len(lines), height)
	v.Scroll(0)

	block := dialog.Render(palette, width, dialog.Frame{
		Title:     v.Title,
		TitleInfo: dialog.ScrollInfo(palette, v.Offset(), v.Rows(), v.Total()),
		Parts:     v.Visible(palette, lines, text, pad),
		Help:      dialog.HelpLine(palette, viewHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(block))

	return dialog.Block{Lines: block, X: x, Y: y}
}

// move scrolls the page for a move command.
func (v *View) move(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves act
	case dialog.CmdUp:
		v.Scroll(-1)
	case dialog.CmdDown:
		v.Scroll(1)
	case dialog.CmdPageUp:
		v.Page(-1)
	case dialog.CmdPageDown:
		v.Page(1)
	case dialog.CmdTop:
		v.Top()
	case dialog.CmdBottom:
		v.Bottom()
	default:
	}
}

// pair puts left and right on one row, right-aligned in width; at least one space separates them.
func pair(left, right string, width int) string {
	gap := width - ansi.StringWidth(left) - ansi.StringWidth(right)

	return left + strings.Repeat(" ", max(gap, 1)) + right
}

// heading is a label followed by a rule that fills the rest of width.
func heading(palette style.Palette, label string, width int) string {
	rule := strings.Repeat(style.SectionSeparator, max(width-ansi.StringWidth(label)-1, 0))

	return palette.Fg(style.FgMoreSubtle, label) + " " + palette.Fg(style.Separator, rule)
}
