package crush

import (
	"encoding/json"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func TestSettingsJSONFormat(t *testing.T) {
	off := false
	want := `{"toolLines":20,"thinkingLines":4,"sidebar":"never","gitMarks":false,"helpStatus":false,` +
		`"toastSeconds":2,"gitSeconds":9}`

	data, err := json.Marshal(settingsFile{
		ToolLines: 20, ThinkingLines: 4, Sidebar: "never", GitMarks: &off, HelpStatus: &off, ToastSeconds: 2, GitSeconds: 9,
	})
	if err != nil || string(data) != want {
		t.Errorf("json = %s, %v; want %s", data, err, want)
	}
}

func TestSettingsStepThroughValues(t *testing.T) {
	tests := []struct {
		name  string
		row   int
		start settingsFile
		want  string
	}{
		{name: "lines from the default", row: 0, want: "Tool card lines: 15"},
		{name: "lines wrap", row: 0, start: settingsFile{ToolLines: 30}, want: "Tool card lines: 5"},
		{name: "odd lines restart", row: 1, start: settingsFile{ThinkingLines: 7}, want: "Thinking box lines: 5"},
		{name: "sidebar never", row: 2, want: "Sidebar: never"},
		{name: "sidebar back", row: 2, start: settingsFile{Sidebar: "never"}, want: "Sidebar: auto"},
		{name: "git marks off", row: 3, want: "Git status marks: off"},
		{name: "statuses off", row: 4, want: "Statuses in the help row: off"},
		{name: "notice", row: 5, want: "Notice seconds: 10"},
		{name: "git refresh", row: 6, want: "Git refresh seconds: 5"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := tt.start
			settingRows[tt.row].next(&s)

			if got := settingLabels(s)[tt.row]; got != tt.want {
				t.Errorf("label = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSettingLabelsShowTheDefaults(t *testing.T) {
	want := []string{
		"Tool card lines: 10", "Thinking box lines: 10", "Sidebar: auto", "Git status marks: on",
		"Statuses in the help row: on", "Notice seconds: 5", "Git refresh seconds: 3",
	}

	if got := settingLabels(settingsFile{}); !slices.Equal(got, want) {
		t.Errorf("labels = %q, want %q", got, want)
	}

	if (settingsFile{}).gitInterval() != 3*time.Second {
		t.Error("the default git interval changed")
	}
}

func TestWriteSettingsRoundTrip(t *testing.T) {
	path := filepath.Join(t.TempDir(), "pig-crush", "settings.json")
	off := false

	err := writeSettings(path, settingsFile{ToolLines: 15, GitMarks: &off})
	if err != nil {
		t.Fatal(err)
	}

	got := readSettings(path)
	if got.ToolLines != 15 || got.GitMarks == nil || *got.GitMarks {
		t.Errorf("read back %+v", got)
	}

	if broken := readSettings(filepath.Join(t.TempDir(), "none.json")); broken != (settingsFile{}) {
		t.Errorf("missing file = %+v, want the defaults", broken)
	}
}
