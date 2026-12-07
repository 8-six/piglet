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
	"github.com/8-six/pig-crush/frontend/settings"
	"github.com/8-six/pig-crush/frontend/style"
)

const (
	tabsTitle = "Settings"
)

// settingsUI is what the settings dialog remembers: the tab, the row picked in each tab, the value being typed, and the
// values asked of PiG that no frame shows yet.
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

// setRow is one row of the settings dialog: a PiG setting, one of pig-crush's own, or a field of an extension's page.
type setRow struct {
	id, label, value, source string
	spec                     *settings.Spec  // set for pig-crush's own
	item                     *fe.Setting     // set for PiG's
	field                    *settings.Field // set for an extension's, with its page
	page                     *settings.Page
	header                   bool   // a group title of an extension page, which takes no selection
	note                     string // a dim marker before the value, such as projectNote
}

// projectNote marks a row whose value comes from the workspace's project file, which wins over the one the page edits.
const projectNote = "project"

// own reports whether pig-crush writes the row itself: its own settings and the fields of extension pages.
func (r setRow) own() bool { return r.spec != nil || r.field != nil }

// numeric reports whether the row is typed as a number.
func (r setRow) numeric() bool {
	return (r.spec != nil && r.spec.Kind == settings.Number) || (r.field != nil && r.field.Type == settings.TypeInt)
}

func (r setRow) boolean() bool {
	return r.spec != nil && r.spec.Kind == settings.Bool || r.field != nil && r.field.Type == settings.TypeBool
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
		tab.rows = append(tab.rows, setRow{
			id: item.ID, label: item.Label, value: s.shownValue(item), source: tab.name, item: item,
		})
	}

	specs := settings.Specs()
	crush := setTab{name: settings.TabCrush}

	for i := range specs {
		if query != "" && dialog.Matches(specs[i].Label, query) == nil {
			continue
		}

		spec := &specs[i]
		crush.rows = append(crush.rows, setRow{
			id: spec.ID, label: spec.Label, value: spec.Shown(s.live.cfg), source: crush.name, spec: spec,
		})
	}

	var tabs []setTab

	for _, name := range order {
		if len(byName[name].rows) > 0 {
			tabs = append(tabs, *byName[name])
		}
	}

	tabs = append(tabs, crush)
	tabs = append(tabs, s.pageTabs(query)...)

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

// pageTabs are the pages extensions describe in the live file, one tab each after Crush; a query keeps the fields whose
// label matches.
func (s *session) pageTabs(query string) []setTab {
	pages := settings.Sorted(s.live.state.SettingsTabs)
	tabs := make([]setTab, 0, len(pages))

	for i := range pages {
		tabs = append(tabs, setTab{name: pages[i].Title, rows: s.pageRows(&pages[i], query)})
	}

	return tabs
}

// pageRows are the rows of one page: each group's title, while there is no query, then its fields that match it.
func (s *session) pageRows(page *settings.Page, query string) []setRow {
	doc, project := s.live.pages.Read(page.File), settings.Doc{}
	if page.Project != "" {
		project = s.live.pages.Read(page.Project)
	}

	var rows []setRow

	for g := range page.Groups {
		group := &page.Groups[g]
		if query == "" && group.Title != "" && len(group.Fields) > 0 {
			rows = append(rows, setRow{id: page.ID + "#" + group.Title, label: group.Title, header: true})
		}

		for j := range group.Fields {
			field := &group.Fields[j]
			if query == "" || dialog.Matches(field.Label, query) != nil {
				rows = append(rows, fieldRow(page, field, doc, project))
			}
		}
	}

	return rows
}

// fieldRow is the row of a field: its value in the page's file, or in the project file when that one sets it.
func fieldRow(page *settings.Page, field *settings.Field, doc, project settings.Doc) setRow {
	row := setRow{
		id: page.ID + "/" + field.Key, label: field.Label, value: field.Shown(doc),
		source: page.Title, field: field, page: page,
	}
	if field.Overridden(project) {
		row.value, row.note = field.Shown(project), projectNote
	}

	return row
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

	index = max(slices.IndexFunc(tab.rows, func(r setRow) bool { return r.id == st.picked[tab.name] }), 0)
	if index < len(tab.rows) && tab.rows[index].header {
		index = max(dialog.StepOver(len(tab.rows), index, dialog.CmdDown, tab.isHeader), 0)
	}

	return tab, index
}

// first is the index of the tab's first row that takes the selection, -1 when it has none.
func (t setTab) first() int { return dialog.StepOver(len(t.rows), 0, dialog.CmdTop, t.isHeader) }

// isHeader reports whether row i of the tab is a group title.
func (t setTab) isHeader(i int) bool { return i < len(t.rows) && t.rows[i].header }

// settingsBlock draws the settings dialog for a PiG settings node.
func (s *session) settingsBlock(id string, n fe.Settings) dialog.Block {
	s.syncFilter(id+"/settings", n.Query)

	tabs := s.settingsTabs(n)
	st := s.settingsState(id, tabs)
	tab, at := st.view(tabs)

	rows := make([]dialog.Row, len(tab.rows))

	for i, r := range tab.rows {
		rows[i] = dialog.Row{
			Title: r.label, Info: s.themeName(r.value), Match: dialog.Matches(r.label, s.picker.filter.String()),
			Header: r.header, Note: r.note,
		}

		rows[i].Modified = s.rowModified(r)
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
		Filter: filter, Status: st.status, Note: s.fieldHelp(tab, at), Hints: s.settingsHints(st, tab, at), OnTabs: st.onTabs,
	}, s.columns, s.rows)
}

// rowModified compares owned settings with their effective defaults.
func (s *session) rowModified(r setRow) bool {
	if r.spec != nil {
		return !r.spec.IsDefault(s.live.cfg)
	}

	if r.field != nil {
		return !r.field.IsDefault(s.live.pages.Read(r.page.File))
	}

	return false
}

func (s *session) fieldHelp(tab setTab, at int) string {
	if at >= len(tab.rows) || s.picker.set.onTabs {
		return ""
	}

	r := tab.rows[at]

	help := ""
	if r.spec != nil {
		help = r.spec.Help
	} else if r.field != nil {
		help = r.field.Help
		if at == tab.first() && r.page.Note != "" {
			help = strings.TrimSpace(help + " " + r.page.Note)
		}

		if r.note == projectNote {
			help = strings.TrimSpace(help + " " + r.page.Project + " sets this and wins; a change here edits the global file.")
		}
	}

	if s.picker.filter.String() != "" {
		help = strings.TrimSpace(r.source + " " + style.DetailSeparator + " " + help)
	}

	return help
}

func (s *session) settingsHints(st *settingsUI, tab setTab, at int) []dialog.Hint {
	if st.edit != nil {
		return []dialog.Hint{{Key: keyEnter, Desc: "apply"}, {Key: "esc", Desc: "cancel"}}
	}

	filtering := s.picker.filter.String() != ""

	hints := []dialog.Hint{dialog.HintChoose}
	if filtering {
		hints = append([]dialog.Hint{{Key: "esc", Desc: "clear filter"}}, hints...)
	}

	if !st.onTabs && at < len(tab.rows) {
		hints = append(hints, settingRowHints(tab.rows[at], filtering)...)
	}

	hints = append(hints, dialog.Hint{Key: "tab/shift+tab", Desc: "tabs"})
	if !filtering {
		hints = append(hints, dialog.HintClose)
	}

	return hints
}

//nolint:cyclop,revive // filtering changes which keys remain available to the row
func settingRowHints(r setRow, filtering bool) []dialog.Hint {
	var hints []dialog.Hint

	boolean := r.spec != nil && r.spec.Kind == settings.Bool || r.field != nil && r.field.Type == settings.TypeBool
	text := r.spec != nil && r.spec.Kind == settings.Text || r.field != nil && r.field.Typed() && !r.numeric()

	if boolean && !filtering {
		hints = append(hints, dialog.Hint{Key: "space", Desc: "toggle"})
	}

	if !text && !filtering {
		hints = append(hints, dialog.Hint{Key: style.ArrowLeft + "/" + style.Arrow, Desc: "change"})
	}

	if r.numeric() || text {
		hints = append(hints, dialog.Hint{Key: "enter", Desc: "edit"})
	}

	if r.own() {
		hints = append(hints, dialog.Hint{Key: "ctrl+r", Desc: "reset"})
	}

	return hints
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

// pickerClick acts on a click in a dialog the frontend owns and reports whether it took it.
func (s *session) pickerClick(p pane, at mousePoint, count int) bool {
	if p.id.kind != paneModal || s.viewerOpen() {
		return false
	}

	block := s.mouse.blocks[p.id.index]

	tab, err := strconv.Atoi(s.hotName(at, kindTab))
	if err == nil {
		return s.settingsClick(tab, "", count)
	}

	if block.List == nil || block.List.Node != "" {
		return false
	}

	s.settingsClick(-1, s.hotName(at, kindRow), count)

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
