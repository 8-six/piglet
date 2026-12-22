package frontend

import (
	"strconv"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keybinds"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/livefile"
	"github.com/8-six/truffle/frontend/style"
)

// showLevelToast puts a notice on the top border for toastLife.
func (s *session) showLevelToast(text string, level fe.ToastLevel) {
	if s.mouse.toastTimer != nil {
		s.mouse.toastTimer.Stop()
	}

	s.mouse.toast = text
	s.mouse.toastLevel = level
	s.mouse.toastSeq++
	seq := s.mouse.toastSeq

	s.mouse.toastTimer = time.AfterFunc(s.live.cfg.ToastLife(), func() {
		s.mu.Lock()
		defer s.mu.Unlock()

		if s.closed || s.mouse.toastSeq != seq {
			return
		}

		s.mouse.toast = ""
		_ = s.paint() // a failed repaint is retried by the next one
	})
}

// toastKind maps PiG's levels to the notice badges.
func toastKind(level fe.ToastLevel) string {
	switch level { //nolint:exhaustive // anything but warning or error is an info toast
	case fe.ToastWarning:
		return "warning"
	case fe.ToastError:
		return "error"
	default:
		return "info"
	}
}

// openTodo shows the To-Do overlay.
func (s *session) openTodo() {
	s.refreshLive()
	s.todos.Open()
	s.viewer = viewerTodo
	s.clearHover()
	s.mouse.clearSelection()
}

// todoInput handles a key while the To-Do overlay is open and reports whether it took it; its own key closes it again.
func (s *session) todoInput(input string) bool {
	closes, taken := keybinds.OpensTodo(input), true
	if !closes {
		closes, taken = s.todos.Key(input)
	}

	if !taken {
		return false
	}

	if closes {
		s.closeViewerAndOverlay()
	}

	s.mouse.clearSelection()
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// todoView is the To-Do overlay. Tasks is the live file's list, set before each Render; the zero value is ready.
type todoView struct {
	dialog.Pane

	Tasks []livefile.Task
}

// Open starts at the top of the list.
func (v *todoView) Open() { v.Rewind() }

// Render draws the overlay centred in area, as tall as the list needs.
func (v *todoView) Render(palette style.Palette, area dialog.Area) dialog.Block {
	width, height := dialog.Size(area)
	text := max(1, width-dialog.BorderCells-todoGutter*2-todoBarCells)

	lines := livefile.TodoRows(palette, v.Tasks, text)
	if len(lines) == 0 {
		lines = []string{palette.Fg(style.FgSubtle, todoEmptyList)}
	}

	v.Fit(len(lines), height)
	v.Scroll(0)

	block := dialog.Render(palette, width, dialog.Frame{
		Title: "To-Do", Meta: v.progress(palette), Parts: v.Visible(palette, lines, text, todoGutter),
		Help: dialog.HelpLine(palette, todoHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(block))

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
		if task.Status == todoCompleted {
			done++
		}
	}

	if len(v.Tasks) == 0 {
		return ""
	}

	return " " + palette.Fg(style.FgMostSubtle, strconv.Itoa(done)+" of "+strconv.Itoa(len(v.Tasks))+" done")
}
