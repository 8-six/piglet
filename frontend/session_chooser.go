package frontend

import (
	"slices"
	"strconv"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/modelpicker"
	"github.com/8-six/pig-crush/frontend/settings"
	"github.com/8-six/pig-crush/frontend/style"
)

// The commands PiG itself runs to switch the model and the thinking level without opening anything.
const (
	modelCommand    = "/model "
	thinkingCommand = "/thinking "
	chooserID       = "pig-crush/choose"

	keyEnter  = "enter"
	keyEsc    = "esc"
	keyCancel = "cancel"
	starFrom  = 2 // cells from the overlay's left edge to the star: the border and the row's padding
)

// chooser is the overlay that lists the models or the thinking levels, opened from the sidebar.
type chooser struct {
	open     bool
	kind     string // modelpicker.PickModel, modelpicker.PickThinking or palettePick
	filter   editor.Field
	selected int    // index into the filtered entries
	native   string // id of PiG's own selector this overlay stands in for, or ""
}

// entries are the rows of the open overlay for the filter text.
func (s *session) entries() []modelpicker.Entry {
	list, query := s.chooseList(), s.choose.filter.String()

	switch s.choose.kind {
	case modelpicker.PickThinking:
		return list.LevelEntries(query)
	case palettePick:
		return paletteEntries(query, s.live.view().Commands)
	default:
		return modelRows(list.Entries(query))
	}
}

// modelRows inserts group labels without changing the model order used for cycling.
func modelRows(entries []modelpicker.Entry) []modelpicker.Entry {
	var rows []modelpicker.Entry

	group := ""

	for _, entry := range entries {
		next := entry.Detail
		if entry.Tag == modelpicker.PinnedTag {
			next = "Pinned"
		}

		if next != group {
			rows = append(rows, modelpicker.Entry{Title: next, Header: true})
			group = next
		}

		rows = append(rows, entry)
	}

	return rows
}

// chooseList is the live file's models with the pins of the settings file.
func (s *session) chooseList() modelpicker.List {
	list := modelpicker.List{}
	if state := s.live.state.Models; state != nil {
		list = *state
	}

	list.Pinned = s.live.cfg.PinnedModels

	return list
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

	s.choose.selected = firstChoice(entries)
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
		rows[i] = dialog.Row{Title: e.Title, Info: e.Info, Header: e.Header, Match: dialog.Matches(e.Title, query)}
		if s.choose.kind == palettePick {
			rows[i].Info = e.Detail
		}

		if e.Default {
			rows[i].InfoTag = "default"
		}

		if e.Current {
			rows[i].Note = style.Check
		}

		if s.choose.kind == modelpicker.PickModel && !e.Header {
			rows[i].Pin = dialog.PinOff
			if e.Tag == modelpicker.PinnedTag {
				rows[i].Pin = dialog.PinOn
			}
		}
	}

	title, confirm := "Select model", "confirm"

	switch s.choose.kind {
	case modelpicker.PickThinking:
		title = "Reasoning Effort"
	case palettePick:
		title, confirm = "Commands", "run"
	default:
	}

	f := s.choose.filter
	hints := []dialog.Hint{dialog.HintChoose, {Key: keyEnter, Desc: confirm}, dialog.HintClose}

	if s.choose.kind == modelpicker.PickModel {
		hints = []dialog.Hint{dialog.HintChoose, {Key: keyEnter, Desc: confirm}, dialog.HintPin, dialog.HintClose}
	}

	return s.modal.Choose(s.palette, chooserID, dialog.Choice{
		Title: title, Rows: rows, Selected: min(s.choose.selected, len(rows)-1),
		Filter: dialog.Input{Text: f.String(), Cursor: f.Cursor, Anchor: f.Anchor}, Hints: hints,
	}, s.dialogArea())
}

// overlayInput hands a key to the skill viewer or the model overlay, whichever is open.
func (s *session) overlayInput(input string) bool {
	if s.viewerOpen() {
		return s.viewerInput(input)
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
		s.dismissNative()
		s.choose = chooser{}
	case dialog.CmdSelect:
		s.applyChoice(entries)
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		s.chooserMove(cmd, len(entries))
	default:
		if s.pinKey(key) {
			s.togglePin(entries, s.choose.selected)

			break
		}

		if !s.chooserFilter(key) {
			return key.Char("c")
		}

		s.choose.selected = firstChoice(s.entries())
	}

	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// pinKey reports whether key pins the highlighted model: `p` while the filter is empty, `alt+p` always, since `p` is
// also the first letter of a filter.
func (s *session) pinKey(key keys.Key) bool {
	if s.choose.kind != modelpicker.PickModel {
		return false
	}

	return key.Alt && !key.Ctrl && key.Text == "p" || key.Plain() && key.Text == "p" && s.choose.filter.String() == ""
}

// togglePin pins the model of the row at, or unpins it, in the settings file, and keeps the highlight on it.
func (s *session) togglePin(entries []modelpicker.Entry, at int) {
	if at < 0 || at >= len(entries) || entries[at].Header {
		return
	}

	path := s.live.settingsPath(s.env.Getenv)
	if path == "" {
		s.showLevelToast("No settings file: the agent directory is unknown", fe.ToastError)

		return
	}

	spec := entries[at].Value
	cfg := settings.Load(path)
	cfg.PinnedModels = modelpicker.Toggle(cfg.PinnedModels, spec)

	err := settings.Write(path, cfg)
	if err != nil {
		s.showLevelToast("Cannot save the pin: "+err.Error(), fe.ToastError)

		return
	}

	s.live.cfg.PinnedModels = cfg.PinnedModels

	s.choose.selected = max(0, slices.IndexFunc(s.entries(), func(e modelpicker.Entry) bool { return e.Value == spec }))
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

func firstChoice(entries []modelpicker.Entry) int {
	for i, entry := range entries {
		if !entry.Header {
			return i
		}
	}

	return -1
}

func (s *session) chooserMove(cmd dialog.Command, total int) {
	entries := s.entries()

	at := dialog.StepOver(total, s.choose.selected, cmd, func(i int) bool { return i < len(entries) && entries[i].Header })

	if at >= 0 && at < len(entries) {
		s.choose.selected = at
	}
}

// applyChoice closes the overlay and carries out the picked row: a command runs, a model or level is sent to PiG, which
// takes it only while the editor takes input.
func (s *session) applyChoice(entries []modelpicker.Entry) {
	at := min(s.choose.selected, len(entries)-1)
	if at < 0 || entries[at].Header {
		return
	}

	kind, native := s.choose.kind, s.choose.native
	s.choose = chooser{}

	if native != "" && kind != palettePick {
		s.skipNative, s.hideNative = native, native
		s.act(fe.Action{Node: native, Kind: fe.Choose, Item: entries[at].Value})

		return
	}

	switch kind {
	case palettePick:
		s.runCommand(entries[at].Value)
	case modelpicker.PickThinking:
		s.sendCommand(thinkingCommand + entries[at].Value)
	default:
		s.sendCommand(modelCommand + entries[at].Value)
	}
}

// chooserClick moves the selection to the clicked row, id being its index, and a second click picks it.
func (s *session) chooserClick(id string, count int) bool {
	index, err := strconv.Atoi(id)
	if err != nil {
		return false
	}

	entries := s.entries()
	if index < 0 || index >= len(entries) || entries[index].Header {
		return false
	}

	s.choose.selected = index

	if count > 1 {
		s.applyChoice(s.entries())
	}

	return true
}

// chooserPress pins the model whose star was clicked, and otherwise selects or picks the clicked row.
func (s *session) chooserPress(at mousePoint, count int) bool {
	id := s.hotName(at, kindRow)

	index, err := strconv.Atoi(id)
	if err == nil && s.onStar(at) {
		s.togglePin(s.entries(), index)

		return true
	}

	return s.chooserClick(id, count)
}

// onStar reports whether at lies on the star column of the model overlay's rows.
func (s *session) onStar(at mousePoint) bool {
	if s.choose.kind != modelpicker.PickModel || len(s.mouse.blocks) == 0 {
		return false
	}

	left := s.mouse.blocks[0].X + starFrom

	return at.Col >= left && at.Col < left+dialog.PinCells
}

// closeChooser closes the overlay and reports whether it was open.
func (s *session) closeChooser() bool {
	was := s.choose.open
	s.dismissNative()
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

// overlayOpen reports an overlay the frontend owns: the skill viewer or the model overlay.
func (s *session) overlayOpen() bool { return s.viewerOpen() || s.choose.open }
