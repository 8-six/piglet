package frontend

import (
	"slices"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/keybinds"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/settings"
	"github.com/8-six/piglin/frontend/style"
)

const (
	tabsTitle = "Settings"
)

// projectNote marks a row whose value comes from the workspace's project file, which wins over the one the page edits.
const projectNote = "project"

// settingsBlock draws the settings dialog for a PiG settings node.
func (s *session) settingsBlock(id string, n fe.Settings) dialog.Block {
	s.syncFilter(id+"/settings", n.Query)

	tabs := s.settingsTabs(n)
	st := s.settingsState(id, tabs)
	st.onTabs = st.onTabs && !s.settingsBeside()
	tab, at := st.view(tabs)

	rows := make([]dialog.Row, len(tab.rows))

	for i, r := range tab.rows {
		rows[i] = dialog.Row{
			Title: r.label, Info: r.value, Match: dialog.Matches(r.label, s.picker.filter.String()),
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

	title, names := tabsTitle, make([]string, len(tabs))
	for i, t := range tabs {
		names[i] = t.name
	}

	if isSubpage(n) {
		title, names = tabsTitle+" / "+tab.name, nil
	}

	var filter *dialog.Input
	if n.Searchable {
		filter = s.filterInput()
	}

	for _, t := range tabs {
		st.tallest = max(st.tallest, len(t.rows)) // a filter hides rows, which must not shrink the dialog
		st.widest = max(st.widest, ansi.StringWidth(t.name))
	}

	beside := 0
	if s.settingsBeside() {
		beside = st.widest
	}

	return s.modal.Tabs(s.raised, id, dialog.Tabs{
		Title: title, Names: names, Current: slices.Index(names, tab.name), Rows: rows, Selected: selected,
		Filter: filter, Status: st.status, Note: s.fieldHelp(tab, at), Hints: s.settingsHints(st, tab, at), OnTabs: st.onTabs,
		Tallest: st.tallest, Side: beside, Most: settingsWidth,
	}, s.dialogArea())
}

// settingsWidth is the widest the settings get: the sections and the rows beside them.
const settingsWidth = 100

// settingsBeside reports that the sections are a list beside the rows, which a narrow terminal has no room for.
func (s *session) settingsBeside() bool { return s.columns >= layout.Compact }

func (s *session) fieldHelp(tab setTab, at int) string {
	if at >= len(tab.rows) || s.picker.set.onTabs {
		return ""
	}

	r := tab.rows[at]

	help := ""

	switch {
	case r.spec != nil:
		help = r.spec.Help
	case r.item != nil:
		help = r.item.Description
	case r.field != nil:
		help = r.field.Help
		if r.page.Note != "" && at == slices.IndexFunc(tab.rows, func(o setRow) bool { return o.page == r.page }) {
			help = strings.TrimSpace(help + " " + r.page.Note)
		}

		if r.note == projectNote {
			help = strings.TrimSpace(help + " " + r.page.Project + " sets this and wins; a change here edits the global file.")
		}
	default:
	}

	if s.picker.filter.String() != "" {
		help = strings.TrimSuffix(r.source+" "+style.DetailSeparator+" "+help, " "+style.DetailSeparator+" ")
	}

	return help
}

func (s *session) settingsHints(st *settingsUI, tab setTab, at int) []dialog.Hint {
	if st.edit != nil {
		return []dialog.Hint{{Key: keyEnter, Desc: "apply"}, {Key: keyEsc, Desc: keyCancel}}
	}

	filtering := s.picker.filter.String() != ""

	hints := []dialog.Hint{dialog.HintChoose}
	if !st.single {
		hints = append(hints, dialog.Hint{Key: dialog.HintTabs.Key, Desc: "next section"})
	}

	if !st.onTabs && at < len(tab.rows) {
		hints = append(hints, settingRowHints(tab.rows[at], filtering)...)
	}

	switch {
	case filtering:
		hints = append(hints, dialog.HintClear)
	case st.single:
		hints = append(hints, dialog.HintBack)
	default:
		hints = append(hints, dialog.HintClose)
	}

	return hints
}

// Row actions in hint order: change, toggle, edit.
//
//nolint:revive // filtering suppresses the row actions while the filter owns the keys
func settingRowHints(r setRow, filtering bool) []dialog.Hint {
	var hints []dialog.Hint

	boolean := r.boolean()
	text := r.spec != nil && r.spec.Kind == settings.Text || r.field != nil && r.field.Typed() && !r.numeric()

	if !filtering && !boolean && !text {
		hints = append(hints, dialog.Hint{Key: dialog.KeySides, Desc: "change"})
	}

	if !filtering && boolean {
		hints = append(hints, dialog.Hint{Key: "space", Desc: "toggle"})
	}

	if r.numeric() || text {
		hints = append(hints, dialog.Hint{Key: "enter", Desc: "edit"})
	}

	return hints
}

// localSettingsID names the settings view the frontend opens itself.
const localSettingsID = "piglin.settings"

// openSettings opens PiG's settings, which our dialog draws with piglin's own. While PiG takes no command, it shows
// piglin's alone.
func (s *session) openSettings() {
	if s.takesCommands() {
		time.AfterFunc(dialogDelay, func() { s.env.Send(settingsCommand) })

		return
	}

	s.localSettings = true
	s.picker.filter, s.picker.node = editor.NewField(""), ""
	s.picker.set = settingsUI{
		node: localSettingsID, tab: s.picker.lastTab, picked: map[string]string{}, pending: map[string]pendingValue{},
	}
	s.clearHover()
	s.mouse.clearSelection()
}

// settingsCommand is PiG's command that opens its settings.
const settingsCommand = "/settings"

// closesSettings closes the open settings on the key that opens them.
func (s *session) closesSettings(input string) bool {
	id, node, ok := s.pickerNode()
	if _, isSettings := node.(fe.Settings); !ok || !isSettings || !keybinds.OpensSettings(input) {
		return false
	}

	s.act(fe.Action{Node: id, Kind: fe.Dismiss})

	return true
}

// localSettingsNode is the node of the open dialog, without PiG rows.
func (s *session) localSettingsNode() fe.Settings {
	return fe.Settings{Searchable: true, Query: s.picker.filter.String()}
}

// settingsState keeps the dialog's state for the node, starting over for another one.
func (s *session) settingsState(id string, tabs []setTab) *settingsUI {
	st := &s.picker.set
	if st.node != id {
		*st = settingsUI{
			node: id, tab: s.picker.lastTab, picked: map[string]string{}, pending: map[string]pendingValue{},
		}
	}

	if !slices.ContainsFunc(tabs, func(t setTab) bool { return t.name == st.tab }) {
		st.tab = tabs[0].name
	}

	st.single = len(tabs) == 1

	if s.picker.filter.String() == "" && !st.single {
		s.picker.lastTab = st.tab
	}

	return st
}
