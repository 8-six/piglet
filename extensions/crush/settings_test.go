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
		`"toastSeconds":2,"gitSeconds":9,"workingAnimation":"waves","workingLabel":"Busy",` +
		`"imageBlocks":false,"toolBlocks":"full"}`

	data, err := json.Marshal(settingsFile{
		ToolLines: 20, ThinkingLines: 4, Sidebar: "never", GitMarks: &off, HelpStatus: &off, ToastSeconds: 2, GitSeconds: 9,
		WorkingAnimation: "waves", WorkingLabel: "Busy", ImageBlocks: &off, ToolBlocks: "full",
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
		{name: "sidebar width", row: 3, want: "Sidebar width: 44"},
		{name: "sidebar width wraps", row: 3, start: settingsFile{SidebarWidth: 60}, want: "Sidebar width: 24"},
		{name: "git marks off", row: 4, want: "Git status marks: off"},
		{name: "statuses off", row: 5, want: "Statuses in the help row: off"},
		{name: "notice", row: 6, want: "Notice seconds: 10"},
		{name: "animation from the default", row: 7, want: "Working animation: waves"},
		{name: "animation wraps", row: 7, start: settingsFile{WorkingAnimation: "none"}, want: "Working animation: shimmer"},
		{name: "animation unknown", row: 7, start: settingsFile{WorkingAnimation: "x"}, want: "Working animation: waves"},
		{name: "git refresh", row: 8, want: "Git refresh seconds: 5"},
		{name: "contrast", row: 9, want: "Sidebar contrast: normal"},
		{name: "contrast back", row: 9, start: settingsFile{SidebarContrast: "normal"}, want: "Sidebar contrast: dim"},
		{name: "usage style", row: 10, want: "Usage style: card"},
		{name: "image blocks off", row: 11, want: "Image blocks: off"},
		{name: "tool blocks full", row: 12, want: "Tool blocks: full"},
		{name: "context grid compact", row: 14, want: "Context grid: compact"},
		{name: "context grid wraps", row: 14, start: settingsFile{ContextGrid: "off"}, want: "Context grid: blocks"},
		{name: "tool blocks back", row: 12, start: settingsFile{ToolBlocks: "full"}, want: "Tool blocks: compact"},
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
		"Tool card lines: 10", "Thinking box lines: 10", "Sidebar: auto", "Sidebar width: 40", "Git status marks: on",
		"Statuses in the help row: on", "Notice seconds: 5", "Working animation: shimmer",
		"Git refresh seconds: 3", "Sidebar contrast: dim", "Usage style: compact",
		"Image blocks: on", "Tool blocks: compact", "Theme swatches: on", "Context grid: blocks",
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

func TestAnimationChoicesPinTheFrontendPresets(t *testing.T) {
	// frontend/working.Presets lists the same names in the same order; each side pins its own copy.
	want := []string{"shimmer", "waves", "dna", "cylon", "snake", "dots", "pulse", "none"}
	if !slices.Equal(animationChoices, want) {
		t.Errorf("animationChoices = %v, want %v", animationChoices, want)
	}
}

func TestContextGridKeyPinsTheFrontend(t *testing.T) {
	// frontend/settings.Settings reads the same key; each side pins its own copy.
	data, err := json.Marshal(settingsFile{ContextGrid: "compact"})
	if err != nil || string(data) != `{"contextGrid":"compact"}` {
		t.Errorf("json = %s, %v", data, err)
	}
}
