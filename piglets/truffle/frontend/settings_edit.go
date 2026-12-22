package frontend

import (
	"fmt"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/settings"
)

// writeField writes v into the page's file, or shows why it cannot; a nil v clears the key.
func (s *session) writeField(st *settingsUI, row setRow, v any) {
	err := settings.ApplyField(*row.page, *row.field, v)
	if err != nil {
		st.status = fmt.Sprintf("Cannot save: %v", err)
	}
}

// resetRow gives truffle's own setting its default.
func (s *session) resetRow(st *settingsUI, row setRow) {
	if row.field != nil {
		s.writeField(st, row, nil)

		return
	}

	s.change(st, func(cur *settings.Settings) error {
		row.spec.Reset(cur)

		return nil
	})
}

// applySpec sets one of truffle's settings to value.
func (s *session) applySpec(st *settingsUI, spec settings.Spec, value string) {
	s.change(st, func(cur *settings.Settings) error { return spec.Apply(cur, value) })
}

// change edits the settings file with mutate and applies the result at once; an error is shown in the dialog.
func (s *session) change(st *settingsUI, mutate func(*settings.Settings) error) {
	path := s.live.settingsPath(s.env.Getenv)
	if path == "" {
		st.status = "No settings file: the agent directory is unknown"

		return
	}

	cur := settings.Load(path)

	err := mutate(&cur)
	if err != nil {
		st.status = err.Error()

		return
	}

	err = settings.Write(path, cur)
	if err != nil {
		st.status = fmt.Sprintf("Cannot save: %v", err)

		return
	}

	s.applySettings()
}

// editKey types into the open input: enter applies the value, esc leaves it.
func (s *session) editKey(st *settingsUI, row setRow, key keys.Key) {
	switch {
	case key.Name == keys.Escape:
		st.edit, st.status = nil, ""
	case key.Name == keys.Enter:
		s.commitEdit(st, row)
	case key.Char("c") && st.edit.HasSelection():
		s.copySelection(*st.edit)
	case key.Char("x") && st.edit.HasSelection():
		s.copySelection(*st.edit)
		st.edit.DeleteSelection()
	default:
		st.edit.Press(key)
	}
}

// commitEdit applies the typed value, or shows why it is not one.
func (s *session) commitEdit(st *settingsUI, row setRow) {
	value := strings.TrimSpace(st.edit.String())

	if row.field != nil {
		parsed, err := row.field.Parse(value)
		if err != nil {
			st.status = err.Error()

			return
		}

		st.edit, st.status = nil, ""
		s.writeField(st, row, parsed)

		return
	}

	_, err := row.spec.Validate(value)
	if err != nil {
		st.status = err.Error()

		return
	}

	st.edit, st.status = nil, ""
	s.applySpec(st, *row.spec, value)
}

// actLocal carries out an action on the local settings view; nothing else it can be asked is PiG's to do.
func (s *session) actLocal(action fe.Action) {
	if action.Kind == fe.Dismiss {
		s.localSettings = false
	}
}
