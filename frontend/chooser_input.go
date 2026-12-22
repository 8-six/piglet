package frontend

import (
	"slices"
	"strconv"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/modelpicker"
	"github.com/8-six/truffle/frontend/settings"
)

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

func firstChoice(entries []modelpicker.Entry) int {
	for i, entry := range entries {
		if !entry.Header {
			return i
		}
	}

	return -1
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
	case modePick:
		s.sendCommand(modeCommand + entries[at].Value)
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
