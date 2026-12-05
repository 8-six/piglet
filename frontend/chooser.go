package frontend

import (
	"strconv"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/models"
	"github.com/8-six/pig-crush/frontend/mouse"
	"github.com/8-six/pig-crush/frontend/style"
)

// Commands the extension registers to switch the model and the thinking level without opening anything.
// hintEsc is the key name of the close hint.
const hintEsc = "esc"

const (
	modelCommand    = "/crush-model "
	thinkingCommand = "/crush-thinking "
	chooserID       = "pig-crush/choose"
)

// chooser is the overlay that lists the models or the thinking levels, opened from the sidebar.
type chooser struct {
	open     bool
	kind     string // models.PickModel or models.PickThinking
	filter   editor.Field
	selected int // index into the filtered entries
}

// entries are the rows of the open overlay for the filter text.
func (s *session) entries() []models.Entry {
	list := s.chooseList()
	if s.choose.kind == models.PickThinking {
		return list.LevelEntries(s.choose.filter.String())
	}

	return list.Entries(s.choose.filter.String())
}

func (s *session) chooseList() models.List {
	if list := s.live.state.Models; list != nil {
		return *list
	}

	return models.List{}
}

// openChooser opens the overlay for the model or the thinking level; without the extension's data it says so.
func (s *session) openChooser(kind string) {
	s.choose = chooser{open: true, kind: kind, filter: editor.NewField("")}
	s.choose.filter.Text = nil
	s.choose.filter.Cursor, s.choose.filter.Anchor = 0, 0

	entries := s.entries()
	if len(entries) == 0 {
		s.choose = chooser{}
		s.showLevelToast("No models to choose from yet", fe.ToastError)

		return
	}

	for i, e := range entries {
		if e.Current {
			s.choose.selected = i
		}
	}

	s.mouse.clearSelection()
	s.clearHover()
}

// chooserBlock draws the open overlay.
func (s *session) chooserBlock() dialog.Block {
	entries := s.entries()
	rows := make([]dialog.Row, len(entries))
	query := s.choose.filter.String()

	for i, e := range entries {
		rows[i] = dialog.Row{Title: e.Title, Info: e.Detail, Tag: e.Tag, Match: dialog.Matches(e.Title, query)}
		if e.Current {
			rows[i].Note = style.Check
		}
	}

	title := "Switch Model"
	if s.choose.kind == models.PickThinking {
		title = "Reasoning Effort"
	}

	f := s.choose.filter

	return s.modal.Choose(s.palette, chooserID, dialog.Choice{
		Title: title, Rows: rows, Selected: min(s.choose.selected, len(rows)-1),
		Filter: dialog.Input{Text: f.String(), Cursor: f.Cursor, Anchor: f.Anchor},
		Hints:  []dialog.Hint{{Key: "↑/↓", Desc: "choose"}, {Key: "enter", Desc: "confirm"}, {Key: hintEsc, Desc: "cancel"}},
	}, s.columns, s.rows)
}

// overlayInput hands a key to the skill viewer or the model overlay, whichever is open.
func (s *session) overlayInput(input string) bool {
	if s.viewerOpen() {
		return s.skillInput(input)
	}

	return s.chooserInput(input)
}

// chooserInput handles a key while the overlay is open and reports it took it; terminal replies and ctrl+c stay with
// PiG.
func (s *session) chooserInput(input string) bool {
	key, ok := keys.Parse(input)
	if !ok {
		return false
	}

	if key.Release {
		return true
	}

	entries := s.entries()

	switch cmd := dialog.Bind(key); cmd { //nolint:exhaustive // the other commands are filter text or nothing
	case dialog.CmdClose:
		s.choose = chooser{}
	case dialog.CmdSelect:
		s.applyChoice(entries)
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown:
		s.chooserMove(cmd, len(entries))
	default:
		if !s.chooserFilter(key) {
			return key.Char("c")
		}

		s.choose.selected = 0
	}

	_ = s.paint()

	return true
}

// chooserFilter edits the filter field with a key and reports whether the field took it.
func (s *session) chooserFilter(key keys.Key) bool {
	f := &s.choose.filter

	switch {
	case key.Char("c") && f.HasSelection():
		s.copySelection(*f)
	case key.Char("x") && f.HasSelection():
		s.copySelection(*f)
		f.DeleteSelection()
	default:
		return f.Press(key)
	}

	return true
}

func (s *session) chooserMove(cmd dialog.Command, total int) {
	if at := dialog.Step(total, s.choose.selected, cmd); at >= 0 {
		s.choose.selected = at
	}
}

// applyChoice sends the command of the picked row and closes the overlay. The command opens nothing, so it runs only
// while the editor takes input; otherwise an error notice says why nothing changed.
func (s *session) applyChoice(entries []models.Entry) {
	at := min(s.choose.selected, len(entries)-1)
	if at < 0 {
		return
	}

	command := modelCommand
	if s.choose.kind == models.PickThinking {
		command = thinkingCommand
	}

	s.choose = chooser{}

	if ed, ok := editorNode(s.dock); !ok || !ed.Sendable || s.env.Send == nil {
		s.showLevelToast("Cannot change it now: PiG is not taking input", fe.ToastError)

		return
	}

	s.env.Send(command + entries[at].Value)
}

// chooserClick moves the selection to the clicked row, id being its index, and a second click picks it.
func (s *session) chooserClick(id string, count int) bool {
	index, err := strconv.Atoi(id)
	if err != nil {
		return false
	}

	s.choose.selected = index

	if count > 1 {
		s.applyChoice(s.entries())
	}

	return true
}

// closeChooser closes the overlay and reports whether it was open.
func (s *session) closeChooser() bool {
	was := s.choose.open
	s.choose = chooser{}
	s.clearHover()

	return was
}

// chooserWheelCommand is the move a wheel turn makes: one row per notch.
func chooserWheelCommand(delta int) dialog.Command {
	if delta < 0 {
		return dialog.CmdUp
	}

	return dialog.CmdDown
}

// ownClick takes a click that the model overlay or an image block in the composer owns, and reports whether it did and
// whether the screen changed.
func (s *session) ownClick(p pane, at mouse.Point, count int) (handled, changed bool) {
	switch {
	case s.ctxOpen && p.id.kind != paneModal:
		return true, s.closeSkill()
	case s.ctxOpen:
		return true, s.contextClick(at)
	case s.choose.open && p.id.kind != paneModal:
		return true, s.closeChooser()
	case s.choose.open:
		return true, s.chooserClick(s.hotName(at, kindRow), count)
	case p.id.kind == paneEditor:
		clicked := s.clickBlock(p, at)

		return clicked, clicked
	default:
		return false, false
	}
}

// overlayOpen reports an overlay the frontend owns: the skill viewer or the model overlay.
func (s *session) overlayOpen() bool { return s.viewerOpen() || s.choose.open }

// viewerOpen reports whether the skill viewer, the keybinds overlay or the Context overlay shows; they scroll alike.
func (s *session) viewerOpen() bool { return s.skillOpen || s.keysOpen || s.ctxOpen }
