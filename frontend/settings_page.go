package frontend

import (
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/editor"
	"github.com/8-six/truffle/frontend/settings"
	"github.com/8-six/truffle/frontend/style"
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
	}, s.dialogArea())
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
		return []dialog.Hint{{Key: keyEnter, Desc: "apply"}, {Key: keyEsc, Desc: keyCancel}}
	}

	filtering := s.picker.filter.String() != ""

	hints := []dialog.Hint{dialog.HintChoose}
	if filtering {
		hints = append([]dialog.Hint{{Key: keyEsc, Desc: "clear filter"}}, hints...)
	}

	hints = append(hints, dialog.Hint{Key: "tab/shift+tab", Desc: "tabs"})
	if !st.onTabs && at < len(tab.rows) {
		hints = append(hints, settingRowHints(tab.rows[at], filtering)...)
	}

	if !filtering {
		hints = append(hints, dialog.HintClose)
	}

	return hints
}

// settingRowHints are the actions a row takes, in the one settings hint order: change, toggle, then edit.
//
//nolint:revive // filtering suppresses the row actions while the filter owns the keys
func settingRowHints(r setRow, filtering bool) []dialog.Hint {
	var hints []dialog.Hint

	boolean := r.boolean()
	text := r.spec != nil && r.spec.Kind == settings.Text || r.field != nil && r.field.Typed() && !r.numeric()

	if !filtering && !boolean && !text {
		hints = append(hints, dialog.Hint{Key: style.ArrowLeft + "/" + style.Arrow, Desc: "change"})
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
const localSettingsID = "truffle.settings"

// openSettings shows the tabbed settings dialog on its Truffle tab.
func (s *session) openSettings() {
	s.localSettings = true
	s.picker.filter, s.picker.node = editor.NewField(""), ""
	s.picker.set = settingsUI{
		node: localSettingsID, tab: settings.TabTruffle, picked: map[string]string{}, pending: map[string]pendingValue{},
	}
	s.clearHover()
	s.mouse.clearSelection()
}

// localSettingsNode is the node the dialog is drawn from while it is open: no PiG rows, and a query that follows the
// filter field, which only this view edits.
func (s *session) localSettingsNode() fe.Settings {
	return fe.Settings{Searchable: true, Query: s.picker.filter.String()}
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
