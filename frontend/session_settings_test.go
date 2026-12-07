package frontend

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/settings"
)

func TestSettingRowHints(t *testing.T) {
	tests := []struct {
		name string
		row  setRow
		want []dialog.Hint
	}{
		{"bool", setRow{spec: &settings.Spec{Kind: settings.Bool}}, []dialog.Hint{
			{Key: "space", Desc: "toggle"},
			{Key: "←/→", Desc: "change"},
			{Key: "ctrl+r", Desc: "reset"},
		}},
		{"number", setRow{spec: &settings.Spec{Kind: settings.Number}}, []dialog.Hint{
			{Key: "←/→", Desc: "change"},
			{Key: "enter", Desc: "edit"},
			{Key: "ctrl+r", Desc: "reset"},
		}},
		{"text", setRow{spec: &settings.Spec{Kind: settings.Text}}, []dialog.Hint{
			{Key: "enter", Desc: "edit"},
			{Key: "ctrl+r", Desc: "reset"},
		}},
		{"list", setRow{field: &settings.Field{Type: settings.TypeList}}, []dialog.Hint{
			{Key: "enter", Desc: "edit"},
			{Key: "ctrl+r", Desc: "reset"},
		}},
		{"enum", setRow{spec: &settings.Spec{Kind: settings.Enum}}, []dialog.Hint{
			{Key: "←/→", Desc: "change"},
			{Key: "ctrl+r", Desc: "reset"},
		}},
		{"native", setRow{}, []dialog.Hint{{Key: "←/→", Desc: "change"}}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := settingRowHints(tt.row, false); !slices.Equal(got, tt.want) {
				t.Errorf("hints = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestResetKeyEncodings(t *testing.T) {
	for _, input := range []string{"\x12", "\x1b[114;5u"} {
		key, ok := keys.Parse(input)
		if !ok || !key.Char("r") {
			t.Errorf("Parse(%q) = %+v, %v", input, key, ok)
		}
	}

	key, ok := keys.Parse("r")
	if !ok || !key.Plain() || key.Char("r") {
		t.Errorf("plain r = %+v, %v", key, ok)
	}
}

func TestSettingsKeyResetAndFilter(t *testing.T) {
	for _, input := range []string{"\x12", "\x1b[114;5u"} {
		t.Run(input, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "settings.json")

			err := os.WriteFile(path, []byte(`{"enabled":false}`), 0o600)
			if err != nil {
				t.Fatal(err)
			}

			page := settings.Page{ID: "example", Title: "Example", File: path, Groups: []settings.Group{{
				Fields: []settings.Field{{Key: "enabled", Label: "Enabled", Type: settings.TypeBool, Default: true}},
			}}}
			s := &session{}
			s.live.state.SettingsTabs = []settings.Page{page}
			s.syncFilter("node/settings", "")
			s.picker.set = settingsUI{
				node: "node", tab: "Example", picked: map[string]string{}, pending: map[string]pendingValue{},
			}
			key, _ := keys.Parse(input)
			s.settingsKey("node", fe.Settings{Searchable: true}, key)

			data, err := os.ReadFile(path) //nolint:gosec // path is inside the test temporary directory
			if err != nil || string(data) == `{"enabled":false}` {
				t.Fatalf("reset: %s, %v", data, err)
			}

			key, _ = keys.Parse("r")
			s.settingsKey("node", fe.Settings{Searchable: true}, key)

			if got := s.picker.filter.String(); got != "r" {
				t.Errorf("filter = %q, want r", got)
			}

			if s.picker.filterTimer != nil {
				s.picker.filterTimer.Stop()
			}
		})
	}
}

func TestNumberEditingReplacesValueAndRejectsInvalidInput(t *testing.T) {
	path := filepath.Join(t.TempDir(), "page.json")
	field := settings.Field{Key: "number", Label: "Number", Type: settings.TypeInt, Default: 10, Min: 1, Max: 100}
	page := settings.Page{File: path}

	spec := settings.Specs()[0]
	for _, row := range []setRow{{field: &field, page: &page}, {spec: &spec}} {
		s := &session{}
		st := &settingsUI{}
		s.activate("", st, row, 0)

		for _, input := range []string{"4", "0"} {
			key, _ := keys.Parse(input)
			s.editKey(st, row, key)
		}

		if got := st.edit.String(); got != "40" {
			t.Fatalf("typed value = %q, want 40", got)
		}

		key, _ := keys.Parse("x")
		s.editKey(st, row, key)
		s.commitEdit(st, row)

		if st.status == "" || st.edit == nil {
			t.Fatal("invalid input should leave the editor open with an error")
		}
	}
}

func TestExtensionPageGroupTitlesAreHeadersTheCursorSkips(t *testing.T) {
	file := filepath.Join(t.TempDir(), "x.json")
	page := settings.Page{ID: "example", Title: "Example", File: file, Groups: []settings.Group{
		{Title: "Pruning", Fields: []settings.Field{{Key: "on", Label: "On", Type: settings.TypeBool}}},
		{Title: "Limits", Fields: []settings.Field{{Key: "max", Label: "Max", Type: settings.TypeInt}}},
	}}
	s := &session{}
	s.live.state.SettingsTabs = []settings.Page{page}

	tab := s.pageTabs("")[0]

	labels := make([]string, 0, len(tab.rows))
	for _, r := range tab.rows {
		labels = append(labels, r.label)
	}

	if strings.Join(labels, ",") != "Pruning,On,Limits,Max" || !tab.rows[0].header || tab.rows[1].header {
		t.Fatalf("rows = %v, want each group title before its fields", labels)
	}

	st := &settingsUI{tab: "Example", picked: map[string]string{}}
	if _, at := st.view([]setTab{tab}); at != 1 {
		t.Errorf("the selection starts on the title row %d, want the first field", at)
	}

	s.settingsMove(st, tab, 1, dialog.CmdDown)

	if st.picked["Example"] != "example/max" {
		t.Errorf("down from On picked %q, want it to skip the Limits title", st.picked["Example"])
	}

	if filtered := s.pageTabs("max")[0]; len(filtered.rows) != 1 || filtered.rows[0].header {
		t.Errorf("a filter keeps titles: %+v", filtered.rows)
	}
}

func TestProjectFileValueWinsAndIsMarked(t *testing.T) {
	dir := t.TempDir()
	global, project := filepath.Join(dir, "global.json"), filepath.Join(dir, "project.json")

	for path, data := range map[string]string{global: `{"on":true,"max":5}`, project: `{"max":9}`} {
		err := os.WriteFile(path, []byte(data), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	fields := []settings.Field{
		{Key: "on", Label: "On", Type: settings.TypeBool},
		{Key: "max", Label: "Max", Type: settings.TypeInt},
	}
	page := settings.Page{ID: "p", Title: "P", File: global, Project: project, Groups: []settings.Group{{Fields: fields}}}
	s := &session{}
	s.live.state.SettingsTabs = []settings.Page{page}

	rows := s.pageTabs("")[0].rows
	if rows[0].note != "" || rows[0].value != "on" {
		t.Errorf("a key the project leaves alone: %+v", rows[0])
	}

	if rows[1].note != projectNote || rows[1].value != "9" {
		t.Errorf("the project's max: value %q note %q, want 9 marked project", rows[1].value, rows[1].note)
	}
}
