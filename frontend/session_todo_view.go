// The To-Do overlay: the list crush-todo publishes in the live file, with its progress, scrolled, under the shared
// footer.

package frontend

import (
	"strconv"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/sidebar"
	"github.com/8-six/pig-crush/frontend/style"
)

// todoView is the To-Do overlay. Tasks is the live file's list, set before each Render; the zero value is ready.
type todoView struct {
	dialog.Pane

	Tasks []sidebar.Task
}

// Open starts at the top of the list.
func (v *todoView) Open() { v.Rewind() }

// Render draws the overlay centred in the screen, as tall as the list needs.
func (v *todoView) Render(palette style.Palette, columns, rows int) dialog.Block {
	width, height := dialog.Size(columns, rows)
	text := max(1, width-dialog.BorderCells-todoGutter*2-todoBarCells)

	lines := sidebar.TodoRows(palette, v.Tasks, text)
	if len(lines) == 0 {
		lines = []string{palette.Fg(style.FgSubtle, todoEmptyList)}
	}

	v.Fit(len(lines), height)
	v.Scroll(0)

	block := dialog.Render(palette, width, dialog.Frame{
		Title:     "To-Do",
		TitleInfo: v.progress(palette),
		Parts:     v.Visible(palette, lines, text, todoGutter),
		Help:      dialog.HelpLine(palette, todoHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", columns, rows, width, len(block))

	return dialog.Block{Lines: block, X: x, Y: y}
}

// Key handles one key press and reports whether it closes the overlay; taken is false for what must reach PiG: terminal
// replies and ctrl+c.
func (v *todoView) Key(input string) (closes, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return false, false
	}

	if k.Release {
		return false, true
	}

	cmd := dialog.Bind(k)
	if k.Plain() {
		if k.Text == "q" {
			return true, true
		}

		cmd = dialog.ReadingCommand(k.Text)
	}

	if cmd == dialog.CmdClose {
		return true, true
	}

	v.move(cmd)

	return false, true
}

// move scrolls the list for a move command.
func (v *todoView) move(cmd dialog.Command) {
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

const (
	todoGutter    = 1 // the cell left of the rows
	todoBarCells  = 1 // the scrollbar column
	todoEmptyList = "No list yet: the agent writes one for work with several steps."
)

//nolint:gochecknoglobals // fixed todoHints
var todoHints = []dialog.Hint{dialog.HintScroll, dialog.HintClose}

// progress is "2 of 5 done" right of the title, empty without a list.
func (v *todoView) progress(palette style.Palette) string {
	done := 0

	for _, task := range v.Tasks {
		if task.Status == "completed" {
			done++
		}
	}

	if len(v.Tasks) == 0 {
		return ""
	}

	return " " + palette.Fg(style.FgMostSubtle, strconv.Itoa(done)+" of "+strconv.Itoa(len(v.Tasks))+" done")
}
