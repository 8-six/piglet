package frontend

import (
	"slices"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/modellist"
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
	kind     string // modelpicker.PickModel, modelpicker.PickThinking, modePick, providerPick or palettePick
	filter   editor.Field
	selected int    // index into the filtered entries
	native   string // id of PiG's own selector this overlay stands in for, or ""
	reading  bool   // the list has only the current model so far
	nested   bool   // esc returns to the model overlay
	slideID  string // model whose name and ID are scrolling
	slideAt  int    // frame when that row first took focus
}

// entries are the rows of the open overlay for the filter text.
func (s *session) entries() []modelpicker.Entry {
	list, query := s.chooseList(), s.choose.filter.String()

	switch s.choose.kind {
	case modelpicker.PickThinking:
		return list.LevelEntries(query)
	case modePick:
		return s.modeEntries(query)
	case providerPick:
		return providerEntries(query)
	case palettePick:
		return paletteEntries(query, s.live.view().Commands, s.kitty)
	default:
		if query != "" { // every match shows, in a closed provider too
			return modelRows(list.Entries(query), nil)
		}

		rows := modelRows(list.Entries(query), s.live.cfg.ClosedProviders)

		return append(append(rows, groupGap(rows)...), providersRow())
	}
}

const (
	modePick    = "mode"
	modeCommand = "/agent mode "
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
		Value: livefile.DefaultMode, Title: livefile.DefaultMode, Current: current == livefile.DefaultMode,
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
	row := dialog.Row{Title: e.Title, Info: e.Info, Header: e.Header, Fold: e.Fold, Match: dialog.Matches(e.Title, query)}
	if kind == palettePick {
		row.Info = e.Detail
	}

	if e.Default {
		row.InfoTag = "default"
	}

	if kind != modelpicker.PickModel || e.Header || e.Value == providerPick {
		if e.Current {
			row.Note = icon.Done.String()
		}

		return row
	}

	row.Pin = dialog.PinOff
	if e.Tag == modelpicker.PinnedTag {
		row.Pin = dialog.PinOn
	}

	if e.Current {
		id, rest, _ := strings.Cut(e.Info, " ")
		row.Info = strings.TrimSpace(id + " " + icon.Done.Lead() + rest)
	}

	return row
}

// openChooser opens a picker; without the extension's data it says so.
func (s *session) openChooser(kind string) {
	s.choose = chooser{open: true, kind: kind, filter: editor.NewField("")}
	s.choose.filter.Text = nil
	s.choose.filter.Cursor, s.choose.filter.Anchor = 0, 0

	entries := s.entries()
	if len(entries) == 0 || s.modelsUnknown() { // the live file may be newer than what the watcher last read
		s.refreshLive()
		entries = s.entries()
	}

	if len(entries) == 0 || s.modelsUnknown() {
		s.choose = chooser{}

		message := "No models to choose from yet"

		if kind == modePick {
			message = "No agent modes to choose from yet"
		}

		s.showLevelToast(message, fe.ToastError)

		return
	}

	s.focusCurrent(entries)

	if kind == modelpicker.PickModel {
		s.askModels()
		s.choose.reading = s.live.state.Models.Partial
	}

	s.mouse.clearSelection()
	s.clearHover()
}

// focusCurrent selects the entry in use, else the first one.
func (s *session) focusCurrent(entries []modelpicker.Entry) {
	s.choose.selected = firstChoice(entries)

	if i := slices.IndexFunc(entries, func(e modelpicker.Entry) bool { return e.Current }); i >= 0 {
		s.choose.selected = i
	}
}

// askModels has the list of models read again when it is old, and watches for it.
func (s *session) askModels() {
	modellist.Ask()
	s.wakeLive()
}

// modelsRead gives a list that arrived to what waits for it. focus is the value of the row selected before.
func (s *session) modelsRead(focus string) {
	if models := s.live.state.Models; models == nil || models.Partial {
		return
	}

	if s.choose.reading {
		s.choose.reading = false
		s.focusCurrent(s.entries())
	}

	same := func(e modelpicker.Entry) bool { return e.Value == focus }
	if focus != "" {
		if i := slices.IndexFunc(s.entries(), same); i >= 0 {
			s.choose.selected = i
		}
	}

	if step := s.stepWaits; step != 0 {
		s.stepWaits = 0
		s.stepModel(step)
	}
}

// focusedModel is the value of the model overlay's selected row, "" without one.
func (s *session) focusedModel() string {
	if !s.choose.open || s.choose.kind != modelpicker.PickModel {
		return ""
	}

	entries := s.entries()
	if s.choose.selected < 0 || s.choose.selected >= len(entries) {
		return ""
	}

	return entries[s.choose.selected].Value
}

// modelsUnknown reports that the model overlay has nothing to list because the extension has written no models.
func (s *session) modelsUnknown() bool {
	return s.choose.kind == modelpicker.PickModel && s.live.state.Models == nil
}

// chooserBlock draws the open overlay.
func (s *session) chooserBlock() dialog.Block {
	entries := s.entries()
	rows := make([]dialog.Row, len(entries))
	query := s.choose.filter.String()

	for i, e := range entries {
		rows[i] = chooserRow(s.choose.kind, e, query)
	}

	title, confirm := "Select model", "select"

	switch s.choose.kind {
	case modelpicker.PickThinking:
		title = "Reasoning effort"
	case modePick:
		title = "Switch mode"
	case providerPick:
		title, confirm = providersTitle, "open"
	case palettePick:
		title, confirm = "Commands", "run"
	default:
	}

	f := s.choose.filter
	hints := []dialog.Hint{dialog.HintChoose, {Key: keyEnter, Desc: confirm}, dialog.HintClose}

	status := ""
	if s.choose.reading {
		status = "Reading the models" + style.Ellipsis
	}

	choice := dialog.Choice{
		Title: title, Status: status, Rows: rows, Selected: min(s.choose.selected, len(rows)-1),
		Filter: dialog.Input{Text: f.String(), Cursor: f.Cursor, Anchor: f.Anchor}, Hints: hints,
	}

	if s.choose.nested {
		choice.Hints[len(hints)-1] = dialog.HintBack
	}

	if s.choose.kind == modelpicker.PickModel {
		choice.Hints = []dialog.Hint{
			{Key: keyEnter, Desc: confirm},
			dialog.HintFold,
			{Key: "ctrl+n", Desc: "providers"},
			dialog.HintPin, dialog.HintClose,
		}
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
