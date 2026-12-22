package frontend

import (
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/livefile"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/style"
)

// The commands PiG itself runs to switch the model and the thinking level without opening anything.
const (
	modelCommand    = "/model "
	thinkingCommand = "/thinking "
	chooserID       = "piglin/choose"

	keyEnter  = "enter"
	keyEsc    = "esc"
	keyCancel = "cancel"
	starFrom  = 1 + dialog.RowGutter // cells from the overlay's left edge to the star: the border and the row's lead
)

// chooser is the overlay that lists the models or the thinking levels, opened from the box's border.
type chooser struct {
	open     bool
	kind     string // modelpicker.PickModel, modelpicker.PickThinking or palettePick
	filter   editor.Field
	selected int    // index into the filtered entries
	native   string // id of PiG's own selector this overlay stands in for, or ""
	slideID  string // model whose name and ID are scrolling
	slideAt  int    // frame when that row first took focus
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
			rows = append(rows, groupGap(rows)...)
			rows = append(rows, modelpicker.Entry{Title: next, Header: true})
			group = next
		}

		rows = append(rows, entry)
	}

	return rows
}

// entries are the rows of the open overlay for the filter text.
func (s *session) entries() []modelpicker.Entry {
	list, query := s.chooseList(), s.choose.filter.String()

	switch s.choose.kind {
	case modelpicker.PickThinking:
		return list.LevelEntries(query)
	case modePick:
		return s.modeEntries(query)
	case palettePick:
		return paletteEntries(query, s.live.view().Commands, s.kitty)
	default:
		return modelRows(list.Entries(query))
	}
}

const (
	modePick    = "mode"
	modeCommand = "/agent "
)

// chooseList is the live file's models with the pins of the settings file.
func (s *session) chooseList() modelpicker.List {
	list := modelpicker.List{}
	if state := s.live.state.Models; state != nil {
		list = *state
	}

	list.Pinned = s.live.cfg.PinnedModels

	return list
}

// modeEntries lists the session default and the modes that can run as the primary agent.
func (s *session) modeEntries(query string) []modelpicker.Entry {
	live := s.live.view()
	if live.Agents == nil {
		return nil
	}

	current := livefile.Mode(live)
	choices := []modelpicker.Entry{{
		Value: livefile.DefaultMode, Title: "Default", Current: current == livefile.DefaultMode,
	}}

	for _, m := range live.Agents.Modes {
		if m.Primary() && !strings.EqualFold(m.Name, livefile.DefaultMode) {
			choices = append(choices, modelpicker.Entry{
				Value: m.Name, Title: m.Name,
				Current: strings.EqualFold(m.Name, current),
			})
		}
	}

	return slices.DeleteFunc(choices, func(e modelpicker.Entry) bool {
		_, _, match := dialog.Fuzzy(e.Title, query)

		return !match
	})
}

// chooserRow is the row of one chooser entry: the model pins and puts the current check after the model id.
func chooserRow(kind string, e modelpicker.Entry, query string) dialog.Row {
	row := dialog.Row{Title: e.Title, Info: e.Info, Header: e.Header, Match: dialog.Matches(e.Title, query)}
	if kind == palettePick {
		row.Info = e.Detail
	}

	if e.Default {
		row.InfoTag = "default"
	}

	if kind != modelpicker.PickModel || e.Header {
		if e.Current {
			row.Note = style.Check
		}

		return row
	}

	row.Pin = dialog.PinOff
	if e.Tag == modelpicker.PinnedTag {
		row.Pin = dialog.PinOn
	}

	if e.Current {
		id, rest, _ := strings.Cut(e.Info, " ")
		row.Info = strings.TrimSpace(id + " " + style.Check + " " + rest)
	}

	return row
}

// openChooser opens a picker; without the extension's data it says so.
func (s *session) openChooser(kind string) {
	s.choose = chooser{open: true, kind: kind, filter: editor.NewField("")}
	s.choose.filter.Text = nil
	s.choose.filter.Cursor, s.choose.filter.Anchor = 0, 0

	entries := s.entries()
	if len(entries) == 0 { // the live file may be newer than what the watcher last read
		s.refreshLive()
		entries = s.entries()
	}

	if len(entries) == 0 {
		s.choose = chooser{}

		message := "No models to choose from yet"

		if kind == modePick {
			message = "No agent modes to choose from yet"
		}

		s.showLevelToast(message, fe.ToastError)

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

const (
	modelPickerWidth  = 104
	modelPickerHeight = 28
)

// chooserBlock draws the open overlay.
func (s *session) chooserBlock() dialog.Block {
	entries := s.entries()
	rows := make([]dialog.Row, len(entries))
	query := s.choose.filter.String()

	for i, e := range entries {
		rows[i] = chooserRow(s.choose.kind, e, query)
	}

	title, confirm := "Select model", "confirm"

	switch s.choose.kind {
	case modelpicker.PickThinking:
		title = "Reasoning Effort"
	case modePick:
		title = "Switch Mode"
	case palettePick:
		title, confirm = "Commands", "run"
	default:
	}

	f := s.choose.filter
	hints := []dialog.Hint{dialog.HintChoose, {Key: keyEnter, Desc: confirm}, dialog.HintClose}
	choice := dialog.Choice{
		Title: title, Rows: rows, Selected: min(s.choose.selected, len(rows)-1),
		Filter: dialog.Input{Text: f.String(), Cursor: f.Cursor, Anchor: f.Anchor}, Hints: hints,
	}

	if s.choose.kind == modelpicker.PickModel {
		choice.Hints = []dialog.Hint{dialog.HintChoose, {Key: keyEnter, Desc: confirm}, dialog.HintPin, dialog.HintClose}
		choice.MaxWidth, choice.MaxHeight = modelPickerWidth, modelPickerHeight
		s.slideModel(entries, rows, choice.Selected)
	}

	return s.modal.Choose(s.palette, chooserID, choice, s.dialogArea())
}

// slideModel animates the hovered model, or the keyboard selection when the pointer is elsewhere.
func (s *session) slideModel(entries []modelpicker.Entry, rows []dialog.Row, selected int) {
	at := s.hotIndex()
	if at < 0 || at >= len(entries) || entries[at].Header {
		at = selected
	}

	if at < 0 || at >= len(entries) || entries[at].Header {
		s.choose.slideID = ""

		return
	}

	if s.choose.slideID != entries[at].Value {
		s.choose.slideID, s.choose.slideAt = entries[at].Value, s.tick
	}

	rows[at].Slide = 1 + (s.tick-s.choose.slideAt)/2 //nolint:mnd // one cell every two frames
}

// overlayInput hands a key to the open viewer or the model overlay, whichever is open.
func (s *session) overlayInput(input string) bool {
	if s.viewerOpen() {
		return s.viewerInput(input)
	}

	return s.chooserInput(input)
}

// chooserWheelCommand is the move a wheel turn makes: one row per notch.
func chooserWheelCommand(delta int) dialog.Command {
	if delta < 0 {
		return dialog.CmdUp
	}

	return dialog.CmdDown
}

// closeChooser closes the overlay and reports whether it was open.
func (s *session) closeChooser() bool {
	was := s.choose.open
	s.dismissNative()
	s.choose = chooser{}
	s.clearHover()

	return was
}
