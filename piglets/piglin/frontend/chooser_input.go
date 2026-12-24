package frontend

import (
	"slices"
	"strconv"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/settings"
)

// chooserInput handles a key for the open overlay.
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
		s.leaveChooser()
	case dialog.CmdSelect:
		s.applyChoice(entries)
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		s.chooserMove(cmd, len(entries))
	default:
		if s.foldKey(cmd, entries) || s.providerKeys(key, entries) {
			break
		}

		if s.pinKey(key) {
			s.togglePin(entries, s.choose.selected)

			break
		}

		before := s.choose.filter.String()
		if s.chooserFilter(key); s.choose.filter.String() != before {
			s.choose.selected = firstChoice(s.entries())
		}
	}

	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// leaveChooser clears the filter first, then goes back to the overlay before this one or closes.
func (s *session) leaveChooser() {
	switch {
	case s.choose.filter.String() != "":
		s.choose.filter = editor.NewField("")
		s.choose.selected = firstChoice(s.entries())
	case s.choose.nested:
		s.turnChooser(modelpicker.PickModel)
	default:
		s.dismissNative()
		s.choose = chooser{}
	}
}

// pinKey: "p" while the filter is empty, alt+p always.
func (s *session) pinKey(key keys.Key) bool {
	if s.choose.kind != modelpicker.PickModel {
		return false
	}

	return key.Alt && !key.Ctrl && key.Text == "p" || key.Plain() && key.Text == "p" && s.choose.filter.String() == ""
}

// togglePin pins the model of the row at, or unpins it, in the settings file, and keeps the highlight on it.
func (s *session) togglePin(entries []modelpicker.Entry, at int) {
	if !isModel(entries, at) {
		return
	}

	spec := entries[at].Value

	saved := s.savePicks(func(cfg *settings.Settings) {
		cfg.PinnedModels = modelpicker.Toggle(cfg.PinnedModels, spec)
	})
	if !saved {
		return
	}

	s.choose.selected = max(0, slices.IndexFunc(s.entries(), func(e modelpicker.Entry) bool { return e.Value == spec }))
}

// isModel reports whether row at of the model overlay is a model, and not a header or the providers row.
func isModel(entries []modelpicker.Entry, at int) bool {
	return at >= 0 && at < len(entries) && !entries[at].Header && entries[at].Value != providerPick
}

func firstChoice(entries []modelpicker.Entry) int {
	for i, entry := range entries {
		if !entry.Label() && entry.Value != providerPick {
			return i
		}
	}

	return len(entries) - 1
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
	entries := s.entries()

	label := func(i int) bool { return i < len(entries) && entries[i].Label() }
	at := dialog.StepOver(total, s.choose.selected, cmd, label)

	if at >= 0 && at < len(entries) {
		s.choose.selected = at
	}
}

// applyChoice closes the overlay and runs the pick.
func (s *session) applyChoice(entries []modelpicker.Entry) {
	at := min(s.choose.selected, len(entries)-1)
	if at < 0 || entries[at].Label() {
		return
	}

	if s.applyAction(entries, at) {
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
	case modePick:
		s.sendCommand(modeCommand + entries[at].Value)
	default:
		s.sendCommand(modelCommand + entries[at].Value)
	}
}

// applyAction runs the row at when it is no pick: a provider's header, or a row about the providers.
func (s *session) applyAction(entries []modelpicker.Entry, at int) bool {
	switch {
	case entries[at].Header:
		s.toggleGroup(entries, at)
	case entries[at].Value == providerPick:
		s.turnChooser(providerPick)
	case s.choose.kind == providerPick:
		s.sendProvider(entries[at].Value)
	default:
		return false
	}

	return true
}

// chooserClick moves the selection to the clicked row, id being its index, and a second click picks it. One click is
// enough for a provider's header and the rows about the providers.
func (s *session) chooserClick(id string, count int) bool {
	index, err := strconv.Atoi(id)
	if err != nil {
		return false
	}

	entries := s.entries()
	if index < 0 || index >= len(entries) || entries[index].Header && entries[index].Fold == dialog.FoldNone {
		return false
	}

	s.choose.selected = index

	if s.applyAction(entries, index) {
		return true
	}

	if count > 1 {
		s.applyChoice(s.entries())
	}

	return true
}

// chooserPress pins the model whose star was clicked, and otherwise selects or picks the clicked row.
func (s *session) chooserPress(at mousePoint, count int) bool {
	id := s.hotName(at, kindRow)
	entries := s.entries()

	index, err := strconv.Atoi(id)
	if err == nil && s.onStar(at) && isModel(entries, index) {
		s.togglePin(entries, index)

		return true
	}

	return s.chooserClick(id, count)
}

// onStar reports whether at lies on the star column of the model overlay's rows.
func (s *session) onStar(at mousePoint) bool {
	if s.choose.kind != modelpicker.PickModel || len(s.mouse.blocks) == 0 {
		return false
	}

	left := s.mouse.blocks[0].X + 1 + dialog.RowGutter // the border and the cursor
	if slices.ContainsFunc(s.entries(), func(e modelpicker.Entry) bool { return e.Current && !e.Header }) {
		left += dialog.PinCells // the dot of the model in use
	}

	return at.Col >= left && at.Col < left+dialog.PinCells
}
