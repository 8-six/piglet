package frontend

import (
	"cmp"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/editor"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/mouse"
	"github.com/8-six/pig-crush/frontend/settings"
)

const (
	crushTag    = "crush"
	defaultNote = "default"
	tabsTitle   = "Settings"
)

// settingsUI is what the settings dialog remembers: the tab, the row picked in each tab, the value being typed, and
// the values asked of PiG that no frame shows yet.
type settingsUI struct {
	node    string // id of the PiG settings node this state belongs to
	tab     string
	onTabs  bool              // the keys move between tabs instead of rows
	picked  map[string]string // row id picked per tab
	edit    *editor.Field     // the value being typed into the picked row
	status  string            // the last validation error
	pending map[string]pendingValue
}

type pendingValue struct {
	value string
	at    time.Time
}

// setRow is one row of the settings dialog: a PiG setting or one of pig-crush's own.
type setRow struct {
	id, label, value string
	spec             *settings.Spec // set for pig-crush's own
	item             *fe.Setting    // set for PiG's
}

type setTab struct {
	name string
	rows []setRow
}

// settingsTabs groups the settings: PiG's items in PiG's order by tab, then pig-crush's own. A query shows one tab of
// every match.
func (s *session) settingsTabs(n fe.Settings) []setTab {
	query := s.picker.filter.String()
	byName := map[string]*setTab{}
	order := []string{settings.TabGeneral, settings.TabDisplay, settings.TabImages}

	for _, name := range order {
		byName[name] = &setTab{name: name}
	}

	for i := range n.Items {
		item := &n.Items[i]
		tab := byName[settings.TabFor(item.ID)]
		tab.rows = append(tab.rows, setRow{id: item.ID, label: item.Label, value: s.shownValue(item), item: item})
	}

	specs := settings.Specs()
	crush := setTab{name: settings.TabCrush}

	for i := range specs {
		if query != "" && dialog.Matches(specs[i].Label, query) == nil {
			continue
		}

		spec := &specs[i]
		crush.rows = append(crush.rows, setRow{id: spec.ID, label: spec.Label, value: spec.Shown(s.live.cfg), spec: spec})
	}

	var tabs []setTab

	for _, name := range order {
		if len(byName[name].rows) > 0 {
			tabs = append(tabs, *byName[name])
		}
	}

	tabs = append(tabs, crush)

	if query == "" {
		return tabs
	}

	var all setTab

	all.name = "Results"
	for _, tab := range tabs {
		all.rows = append(all.rows, tab.rows...)
	}

	return []setTab{all}
}

// shownValue is a PiG setting's value, the one just asked for while no frame shows it yet.
func (s *session) shownValue(item *fe.Setting) string {
	if p, ok := s.picker.set.pending[item.ID]; ok && time.Since(p.at) < pendingLife {
		return p.value
	}

	return item.Value
}

// settingsState keeps the dialog's state for the node, starting over for another one.
func (s *session) settingsState(id string, tabs []setTab) *settingsUI {
	st := &s.picker.set
	if st.node != id {
		*st = settingsUI{node: id, picked: map[string]string{}, pending: map[string]pendingValue{}}
	}

	if !slices.ContainsFunc(tabs, func(t setTab) bool { return t.name == st.tab }) {
		st.tab = tabs[0].name
	}

	return st
}

// view is the tab shown now and the index of its picked row, 0 when none was picked or the pick is gone.
func (st *settingsUI) view(tabs []setTab) (tab setTab, index int) {
	tab = tabs[slices.IndexFunc(tabs, func(t setTab) bool { return t.name == st.tab })]

	return tab, max(slices.IndexFunc(tab.rows, func(r setRow) bool { return r.id == st.picked[tab.name] }), 0)
}

// settingsBlock draws the settings dialog for a PiG settings node.
func (s *session) settingsBlock(id string, n fe.Settings) dialog.Block {
	s.syncFilter(id+"/settings", n.Query)

	tabs := s.settingsTabs(n)
	st := s.settingsState(id, tabs)
	tab, at := st.view(tabs)

	rows := make([]dialog.Row, len(tab.rows))

	for i, r := range tab.rows {
		rows[i] = dialog.Row{Title: r.label, Info: r.value, Match: dialog.Matches(r.label, s.picker.filter.String())}

		if r.spec != nil {
			rows[i].Tag = crushTag
			if r.spec.IsDefault(s.live.cfg) {
				rows[i].Note = defaultNote
			}
		}
	}

	selected := at
	if st.onTabs || len(rows) == 0 {
		selected = -1
	}

	if st.edit != nil && at < len(rows) {
		rows[at].Edit = &dialog.Input{Text: st.edit.String(), Cursor: st.edit.Cursor, Anchor: st.edit.Anchor}
		rows[at].Info = ""
	}

	names := make([]string, len(tabs))
	for i, t := range tabs {
		names[i] = t.name
	}

	var filter *dialog.Input
	if n.Searchable {
		filter = s.filterInput()
	}

	return s.modal.Tabs(s.palette, id, dialog.Tabs{
		Title: tabsTitle, Names: names, Current: slices.Index(names, tab.name), Rows: rows, Selected: selected,
		Filter: filter, Status: st.status, Hints: s.settingsHints(st, tab, at),
	}, s.columns, s.rows)
}

func (s *session) settingsHints(st *settingsUI, tab setTab, at int) []dialog.Hint {
	if st.edit != nil {
		return []dialog.Hint{{Key: "enter", Desc: "apply"}, {Key: hintEsc, Desc: "cancel"}}
	}

	hints := []dialog.Hint{{Key: "↑/↓", Desc: "choose"}, {Key: "←/→", Desc: "change"}, {Key: "tab", Desc: "next tab"}}

	if at < len(tab.rows) && tab.rows[at].spec != nil {
		hints = append(hints, dialog.Hint{Key: "backspace", Desc: "default"})
	}

	return append(hints, dialog.Hint{Key: hintEsc, Desc: "close"})
}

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
	case key.Name == keys.Enter, key.Plain() && key.Text == " " && !filtering:
		s.activate(id, st, row, 0)
	case (key.Name == keys.Left || key.Name == keys.Right) && !filtering:
		s.activate(id, st, row, tabDelta(key))
	case row.spec == nil:
		return false
	case s.startsNumber(key, row):
		field := editor.NewField(key.Text)
		st.edit = &field
	case key.Name == keys.Backspace && !filtering, key.Char("r"):
		s.resetRow(st, row)
	default:
		return false
	}

	return true
}

// startsNumber reports a digit typed on a number row, which starts typing its value.
func (s *session) startsNumber(key keys.Key, row setRow) bool {
	return row.spec.Kind == settings.Number && key.Plain() && len(key.Text) == 1 &&
		key.Text[0] >= '0' && key.Text[0] <= '9' && s.picker.filter.String() == ""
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

	if cmd == dialog.CmdUp && at == 0 {
		st.onTabs = true

		return
	}

	if len(tab.rows) == 0 {
		return
	}

	last := len(tab.rows) - 1
	target := map[dialog.Command]int{
		dialog.CmdUp: at - 1, dialog.CmdDown: at + 1, dialog.CmdPageUp: at - pageRows, dialog.CmdPageDown: at + pageRows,
		dialog.CmdTop: 0, dialog.CmdBottom: last,
	}[cmd]

	if cmd == dialog.CmdUp || cmd == dialog.CmdDown {
		target = (target + len(tab.rows)) % len(tab.rows)
	}

	st.picked[tab.name] = tab.rows[min(max(target, 0), last)].id
}

// activate changes the row: dir 1 for right, -1 for left, 0 for enter, which opens the input of a number or text.
func (s *session) activate(id string, st *settingsUI, row setRow, dir int) {
	if row.spec == nil {
		s.activateItem(id, st, row, dir)

		return
	}

	if row.spec.Kind == settings.Text && dir != 0 {
		return
	}

	if row.spec.Kind == settings.Text || (row.spec.Kind == settings.Number && dir == 0) {
		field := editor.NewField(row.spec.Value(s.live.cfg))
		st.edit = &field

		return
	}

	s.applySpec(st, *row.spec, row.spec.Next(s.live.cfg, cmp.Or(dir, 1)))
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
	case row.spec.Kind == settings.Number && key.Plain() && !strings.ContainsAny(key.Text, "0123456789"):
	default:
		st.edit.Press(key)
	}
}

// commitEdit applies the typed value, or shows why it is not one.
func (s *session) commitEdit(st *settingsUI, row setRow) {
	value := strings.TrimSpace(st.edit.String())

	_, err := row.spec.Validate(value)
	if err != nil {
		st.status = err.Error()

		return
	}

	st.edit, st.status = nil, ""
	s.applySpec(st, *row.spec, value)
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
	if err != nil || at < 0 || at >= len(tab.rows) {
		return false
	}

	st.picked[tab.name], st.onTabs, st.edit = tab.rows[at].id, false, nil

	if count > 1 {
		s.activate(id, st, tab.rows[at], 0)
	}

	return true
}

// pickerClick acts on a click in a dialog the frontend owns and reports whether it took it.
func (s *session) pickerClick(p pane, at mouse.Point, count int) bool {
	if p.id.kind != paneModal || s.skillOpen {
		return false
	}

	block := s.mouse.blocks[p.id.index]

	if tab := block.TabAt(at.Row-block.Y, at.Col-block.X); tab >= 0 {
		return s.settingsClick(tab, "", count)
	}

	if block.List == nil || block.List.Node != "" {
		return false
	}

	s.settingsClick(-1, s.itemAt(p, at), count)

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

func isMoveCommand(cmd dialog.Command) bool {
	switch cmd { //nolint:exhaustive // only the moving commands
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		return true
	default:
		return false
	}
}
