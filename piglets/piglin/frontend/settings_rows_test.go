package frontend

import (
	"path/filepath"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/settings"
)

// withPage adds an extension's settings page with one field of each kind.
func withPage(tb testing.TB, s *session) settings.Page {
	tb.Helper()

	page := settings.Page{ID: "p", Title: "Page", File: filepath.Join(tb.TempDir(), "p.json"), Groups: []settings.Group{
		{Title: "Group", Fields: []settings.Field{
			{Key: "on", Label: "Switch", Type: settings.TypeBool, Default: false},
			{Key: "n", Label: "Count", Type: settings.TypeInt, Min: 0, Max: 10, Default: 1},
			{Key: "name", Label: "Name", Type: settings.TypeString, Default: ""},
		}},
	}}
	s.live.state.SettingsTabs = []settings.Page{page}

	return page
}

func TestSettingsTabs_AFilterMakesOneList(t *testing.T) {
	s, _ := testSession(t)
	withPage(t, s)

	node := fe.Settings{Searchable: true, Items: []fe.Setting{{ID: "x", Label: "PiG's own", Value: "true"}}}

	tabs := s.settingsTabs(node)
	last := tabs[len(tabs)-1]

	if len(tabs) != 3 || tabs[0].rows[0].value != "on" || !last.isHeader(0) || last.first() != 1 {
		t.Fatalf("tabs = %+v", tabs)
	}

	s.picker.filter.Text = []rune("switch")

	if got := s.settingsTabs(node); len(got) != 1 || len(got[0].rows) != 1 || got[0].rows[0].label != "Switch" {
		t.Errorf("results before PiG has filtered its own = %+v", got)
	}

	node.Query = "switch"

	if got := s.settingsTabs(node); len(got[0].rows) != 2 {
		t.Errorf("PiG's own results = %+v", got)
	}
}

func TestShownValue_PrefersAFreshPendingValue(t *testing.T) {
	s := &session{}
	s.picker.set.pending = map[string]pendingValue{"a": {value: "false", at: time.Now()}}

	if got := s.shownValue(&fe.Setting{ID: "a", Value: "true"}); got != thinkingOff {
		t.Errorf("pending = %q", got)
	}

	for in, want := range map[string]string{"Auto": "auto", "v1.2": "v1.2", "": "", "true": "on"} {
		if got := normalizeSettingValue(in); got != want {
			t.Errorf("normalize(%q) = %q", in, got)
		}
	}
}

func TestRowModified_AgainstTheDefault(t *testing.T) {
	s, _ := testSession(t)
	page := withPage(t, s)
	row := fieldRow(&page, &page.Groups[0].Fields[0], settings.Doc{}, settings.Doc{"on": true})

	if row.note != projectNote || !row.own() || !row.boolean() || row.numeric() || s.rowModified(row) {
		t.Errorf("row = %+v", row)
	}
}

func TestSpaced_PartsTheGroups(t *testing.T) {
	t.Parallel()

	got := spaced([]setRow{{id: "a", header: true}, {id: "1"}, {id: "b", header: true}, {id: "2"}})
	if len(got) != 5 || !got[2].header || got[2].label != "" || got[3].id != "b" {
		t.Errorf("spaced = %+v", got)
	}
}
