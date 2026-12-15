package frontend

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/settings"
)

// settingsKey drives the settings dialog with a key.
func (s *session) settingsKey(id string, n fe.Settings, key keys.Key) bool {
	s.syncFilter(id+"/settings", n.Query)

	tabs := s.settingsTabs(n)
	st := s.settingsState(id, tabs)
	tab, at := st.view(tabs)

	switch {
	case key.Char("c") && !s.picker.filter.HasSelection() && st.edit == nil:
		return false
	case st.edit != nil:
		s.editKey(st, tab.rows[at], key)

		return true
	}

	st.status = ""

	if s.settingsNav(id, st, tabs, key) {
		return true
	}

	if at < len(tab.rows) && s.rowKey(id, st, tab.rows[at], key) {
		return true
	}

	s.filterKey(id, key)

	return true
}

// settingsNav carries out the keys that leave the dialog or move around in it and reports whether the key was one.
func (s *session) settingsNav(id string, st *settingsUI, tabs []setTab, key keys.Key) bool {
	tab, at := st.view(tabs)

	cmd := dialog.Bind(key)

	switch {
	case cmd == dialog.CmdClose:
		s.settingsEscape(id)
	case cmd == dialog.CmdNextTab, cmd == dialog.CmdPrevTab:
		s.stepTab(st, tabs, tabDelta(key))
	case isMoveCommand(cmd) && (cmd != dialog.CmdTop && cmd != dialog.CmdBottom || s.picker.filter.String() == ""):
		s.settingsMove(st, tab, at, cmd)
	default:
		return st.onTabs && s.tabRowKey(st, tabs, key, cmd)
	}

	return true
}

// tabRowKey handles left, right and enter while the tab row has the keys.
func (s *session) tabRowKey(st *settingsUI, tabs []setTab, key keys.Key, cmd dialog.Command) bool {
	switch cmd { //nolint:exhaustive // the other commands are not the tab row's
	case dialog.CmdLeft, dialog.CmdRight:
		s.stepTab(st, tabs, tabDelta(key))
	case dialog.CmdSelect:
		st.onTabs = false
	default:
		return false
	}

	return true
}

// rowKey changes the picked row: enter or space, left and right, a digit typed on a number, backspace or ctrl+r to
// reset one of pig-crush's own. Space and backspace belong to the filter once it has text.
func (s *session) rowKey(id string, st *settingsUI, row setRow, key keys.Key) bool {
	filtering := s.picker.filter.String() != ""

	switch {
	case key.Name == keys.Enter, key.Plain() && key.Text == " " && !filtering && row.boolean():
		s.activate(id, st, row, 0)
	case (key.Name == keys.Left || key.Name == keys.Right) && !filtering:
		s.activate(id, st, row, tabDelta(key))
	case !row.own():
		return false
	case key.Char("r"):
		s.resetRow(st, row)
	default:
		return false
	}

	return true
}

// settingsEscape clears the filter first, then closes the dialog.
func (s *session) settingsEscape(id string) {
	if s.picker.filter.String() != "" {
		s.picker.filter = editor.NewField("")
		s.picker.typed = time.Now()
		s.scheduleFilter(id)

		return
	}

	s.act(fe.Action{Node: id, Kind: fe.Dismiss})
}

// stepTab shows the tab delta places from the current one, wrapping around.
func (s *session) stepTab(st *settingsUI, tabs []setTab, delta int) {
	at := slices.IndexFunc(tabs, func(t setTab) bool { return t.name == st.tab })
	st.tab = tabs[(at+delta+len(tabs))%len(tabs)].name
}

// settingsMove picks another row; up from the first row moves to the tab row and down from it back.
func (s *session) settingsMove(st *settingsUI, tab setTab, at int, cmd dialog.Command) {
	if st.onTabs {
		if cmd == dialog.CmdDown || cmd == dialog.CmdPageDown {
			st.onTabs = false
		}

		return
	}

	if cmd == dialog.CmdUp && at == tab.first() {
		st.onTabs = true

		return
	}

	if len(tab.rows) == 0 {
		return
	}

	next := dialog.StepOver(len(tab.rows), at, cmd, tab.isHeader)
	if next < 0 {
		return
	}

	st.picked[tab.name] = tab.rows[next].id
}

// activate changes the row: dir 1 for right, -1 for left, 0 for enter, which opens the input of a number or text.
func (s *session) activate(id string, st *settingsUI, row setRow, dir int) {
	if row.field != nil {
		s.activateField(st, row, dir)

		return
	}

	if row.spec == nil {
		s.activateItem(id, st, row, dir)

		return
	}

	if row.spec.Kind == settings.Text && dir != 0 {
		return
	}

	if row.spec.Kind == settings.Text || (row.spec.Kind == settings.Number && dir == 0) {
		field := editor.NewField(row.spec.Value(s.live.cfg))
		field.Anchor = 0
		st.edit = &field

		return
	}

	s.applySpec(st, *row.spec, row.spec.Next(s.live.cfg, cmp.Or(dir, 1)))
}

// activateField changes a field of an extension's page: enter opens the input of a number or a list, left and right
// step a number or flip a switch.
func (s *session) activateField(st *settingsUI, row setRow, dir int) {
	doc := s.live.pages.Read(row.page.File)

	typed := row.field.Type == settings.TypeList || row.field.Type == settings.TypeString

	if typed || (row.field.Type == settings.TypeInt && dir == 0) {
		if dir == 0 {
			field := editor.NewField(row.field.Input(doc))
			field.Anchor = 0
			st.edit = &field
		}

		return
	}

	s.writeField(st, row, row.field.Next(doc, cmp.Or(dir, 1)))
}

// writeField writes v into the page's file, or shows why it cannot; a nil v clears the key.
func (s *session) writeField(st *settingsUI, row setRow, v any) {
	err := settings.ApplyField(*row.page, *row.field, v)
	if err != nil {
		st.status = fmt.Sprintf("Cannot save: %v", err)
	}
}

// activateItem changes a PiG setting: a submenu opens, a value steps through Values.
func (s *session) activateItem(id string, st *settingsUI, row setRow, dir int) {
	item := row.item
	dir = cmp.Or(dir, 1)

	if item.Submenu || len(item.Values) < 2 {
		if dir == 1 {
			s.act(fe.Action{Node: id, Kind: fe.Choose, Item: item.ID})
		}

		return
	}

	at := max(slices.Index(item.Values, row.value), 0)
	next := item.Values[(at+dir+len(item.Values))%len(item.Values)]

	st.pending[item.ID] = pendingValue{value: next, at: time.Now()}
	s.act(fe.Action{Node: id, Kind: fe.SetValue, Item: item.ID, Value: next})
}

// resetRow gives pig-crush's own setting its default.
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

// applySpec sets one of pig-crush's settings to value.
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

func isMoveCommand(cmd dialog.Command) bool {
	switch cmd { //nolint:exhaustive // only the moving commands
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		return true
	default:
		return false
	}
}
