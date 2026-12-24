package frontend

import (
	"cmp"
	"slices"
	"strings"
	"time"
	"unicode"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/editor"
	"github.com/8-six/piglin/frontend/settings"
)

// settingsUI is the dialog's tab, rows, input and pending values.
type settingsUI struct {
	tallest int    // the rows of the longest tab seen
	widest  int    // the cells of the longest tab name seen
	node    string // id of the PiG settings node this state belongs to
	tab     string
	single  bool              // a page without tabs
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

// setRow is one row of the settings dialog: a PiG setting, one of piglin's own, or a field of an extension's page.
type setRow struct {
	id, label, value, source string
	spec                     *settings.Spec  // set for piglin's own
	item                     *fe.Setting     // set for PiG's
	field                    *settings.Field // set for an extension's, with its page
	page                     *settings.Page
	header                   bool   // a group title of an extension page, which takes no selection
	note                     string // a dim marker before the value, such as projectNote
}

// own reports whether piglin writes the row itself: its own settings and the fields of extension pages.
func (r setRow) own() bool { return r.spec != nil || r.field != nil }

// numeric reports whether the row is typed as a number.
func (r setRow) numeric() bool {
	return (r.spec != nil && r.spec.Kind == settings.Number) || (r.field != nil && r.field.Type == settings.TypeInt)
}

func (r setRow) boolean() bool {
	switch {
	case r.spec != nil:
		return r.spec.Kind == settings.Bool
	case r.field != nil:
		return r.field.Type == settings.TypeBool
	default:
		return r.item != nil && len(r.item.Values) == 2 && slices.Contains(r.item.Values, "true") &&
			slices.Contains(r.item.Values, "false")
	}
}

type setTab struct {
	name string
	rows []setRow
}

// settingsTabs groups the settings: PiG's items in PiG's order by tab, then piglin's own.
func (s *session) settingsTabs(n fe.Settings) []setTab {
	if isSubpage(n) {
		return []setTab{s.subpage(n)}
	}

	query := s.picker.filter.String()
	specs := settings.Specs()
	core := setTab{name: settings.TabPiglin}

	for i := range specs {
		if query != "" && dialog.Matches(specs[i].Label, query) == nil {
			continue
		}

		spec := &specs[i]
		core.rows = append(core.rows, setRow{
			id: spec.ID, label: spec.Label, value: spec.Shown(s.live.cfg), source: core.name, spec: spec,
		})
	}

	if query != "" && query != n.Query { // PiG has yet to filter its rows, and a key may pick one that does not match
		n.Items = slices.DeleteFunc(slices.Clone(n.Items), func(item fe.Setting) bool {
			return dialog.Matches(item.Label, query) == nil
		})
	}

	tabs := append(s.hostTabs(n), core)
	tabs = append(tabs, s.pageTabs(query)...)

	if query == "" {
		return tabs
	}

	var all setTab

	all.name = "Results"
	for _, tab := range tabs {
		all.rows = append(all.rows, tab.rows...)
	}

	slices.SortStableFunc(all.rows, func(a, b setRow) int {
		return cmp.Compare(dialog.Rank(b.label, query), dialog.Rank(a.label, query))
	})

	return []setTab{all}
}

// hostTabs are PiG's settings by tab, without the empty tabs.
func (s *session) hostTabs(n fe.Settings) []setTab {
	byName := map[string]*setTab{}
	order := []string{settings.TabGeneral, settings.TabDisplay, settings.TabImages}

	for _, name := range order {
		byName[name] = &setTab{name: name}
	}

	for i := range n.Items {
		item := &n.Items[i]
		if settings.Unused(item.ID) {
			continue
		}

		tab := byName[settings.TabFor(item.ID)]
		tab.rows = append(tab.rows, setRow{
			id: item.ID, label: item.Label, value: s.shownValue(item), source: tab.name, item: item,
		})
	}

	tabs := make([]setTab, 0, len(order))

	for _, name := range order {
		if len(byName[name].rows) > 0 {
			tabs = append(tabs, *byName[name])
		}
	}

	return tabs
}

// isSubpage reports a page that a row of PiG's settings opened. The settings themselves have a filter.
func isSubpage(n fe.Settings) bool { return !n.Searchable }

// subpage is the rows of a page that a row opened, under that row's label.
func (s *session) subpage(n fe.Settings) setTab {
	tab := setTab{name: cmp.Or(s.picker.opened, tabsTitle)}

	for i := range n.Items {
		item := &n.Items[i]
		tab.rows = append(tab.rows, setRow{
			id: item.ID, label: item.Label, value: s.shownValue(item), source: tab.name, item: item,
		})
	}

	return tab
}

// pageTabs are the tabs of the extension pages, filtered by query. Pages with one title share a tab.
func (s *session) pageTabs(query string) []setTab {
	pages := settings.Sorted(s.live.state.SettingsTabs)
	tabs := make([]setTab, 0, len(pages))

	for i := range pages {
		rows := s.pageRows(&pages[i], query)

		at := slices.IndexFunc(tabs, func(t setTab) bool { return t.name == pages[i].Title })
		if at < 0 {
			tabs = append(tabs, setTab{name: pages[i].Title, rows: rows})

			continue
		}

		tabs[at].rows = append(tabs[at].rows, rows...)
	}

	for i := range tabs {
		tabs[i].rows = spaced(tabs[i].rows)
	}

	return tabs
}

// spaced is rows with a blank one before each group but the first.
func spaced(rows []setRow) []setRow {
	out := make([]setRow, 0, len(rows))

	for i, row := range rows {
		if row.header && i > 0 {
			out = append(out, setRow{id: row.id + "/gap", header: true})
		}

		out = append(out, row)
	}

	return out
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
		if query == "" && group.Title != "" && group.Title != page.Title && len(group.Fields) > 0 {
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
		return normalizeSettingValue(p.value)
	}

	return normalizeSettingValue(item.Value)
}

// normalizeSettingValue maps PiG values to on/off and lowercase words.
func normalizeSettingValue(value string) string {
	lower := strings.ToLower(strings.TrimSpace(value))

	switch lower {
	case "true":
		return "on"
	case "false":
		return thinkingOff
	}

	if lower == "" {
		return value
	}

	for _, r := range lower {
		if unicode.IsLetter(r) || unicode.IsSpace(r) || r == '-' || r == '_' {
			continue
		}

		return value
	}

	return lower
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
