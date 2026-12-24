package frontend

import (
	"cmp"
	"slices"
	"strconv"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/settings"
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

// rowKey changes the picked row.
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
	if !s.clearFilter(id) {
		s.act(fe.Action{Node: id, Kind: fe.Dismiss})
	}
}

// clearFilter empties the filter of a dialog of PiG and reports whether it had text.
func (s *session) clearFilter(id string) bool {
	if s.picker.filter.String() == "" {
		return false
	}

	s.picker.filter = editor.NewField("")
	s.picker.typed = time.Now()
	s.scheduleFilter(id)

	return true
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

	if cmd == dialog.CmdUp && at == tab.first() && !st.single && !s.settingsBeside() {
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

// activateField changes a field of an extension page.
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

// activateItem changes a PiG setting: a submenu opens, a value steps through Values.
func (s *session) activateItem(id string, st *settingsUI, row setRow, dir int) {
	item := row.item
	dir = cmp.Or(dir, 1)

	if item.Submenu || len(item.Values) < 2 {
		if dir == 1 {
			s.picker.opened = row.label
			s.act(fe.Action{Node: id, Kind: fe.Choose, Item: item.ID})
		}

		return
	}

	at := max(slices.IndexFunc(item.Values, func(v string) bool { return normalizeSettingValue(v) == row.value }), 0)
	next := item.Values[(at+dir+len(item.Values))%len(item.Values)]

	st.pending[item.ID] = pendingValue{value: next, at: time.Now()}
	s.act(fe.Action{Node: id, Kind: fe.SetValue, Item: item.ID, Value: next})
}

func isMoveCommand(cmd dialog.Command) bool {
	switch cmd { //nolint:exhaustive // only the moving commands
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		return true
	default:
		return false
	}
}

// settingsClick acts on a click in the settings dialog: a tab label, or a row (a second click changes it).
func (s *session) settingsClick(tabHit int, row string, count int) bool {
	id, node, ok := s.pickerNode()
	set, isSettings := node.(fe.Settings)

	if !ok || !isSettings {
		return false
	}

	tabs := s.settingsTabs(set)
	st := s.settingsState(id, tabs)

	if tabHit >= 0 {
		st.tab, st.onTabs = tabs[min(tabHit, len(tabs)-1)].name, false
		st.edit = nil

		return true
	}

	tab, _ := st.view(tabs)

	at, err := strconv.Atoi(row)
	if err != nil || at < 0 || at >= len(tab.rows) || tab.rows[at].header {
		return false
	}

	st.picked[tab.name], st.onTabs, st.edit = tab.rows[at].id, false, nil

	if count > 1 {
		s.activate(id, st, tab.rows[at], 0)
	}

	return true
}

// settingsWheel moves the picked row by delta rows.
func (s *session) settingsWheel(delta int) {
	id, node, ok := s.pickerNode()
	set, isSettings := node.(fe.Settings)

	if !ok || !isSettings {
		return
	}

	tabs := s.settingsTabs(set)
	st := s.settingsState(id, tabs)
	tab, at := st.view(tabs)

	cmd := dialog.CmdDown
	if delta < 0 {
		cmd = dialog.CmdUp
	}

	for range max(delta, -delta) {
		s.settingsMove(st, tab, at, cmd)
		tab, at = st.view(tabs)
	}
}
