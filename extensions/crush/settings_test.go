package crush

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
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

	if broken := readSettings(filepath.Join(t.TempDir(), "none.json")); !reflect.DeepEqual(broken, settingsFile{}) {
		t.Errorf("missing file = %+v, want the defaults", broken)
	}
}

func TestContextGridKeyPinsTheFrontend(t *testing.T) {
	// frontend/settings.Settings reads the same key; each side pins its own copy.
	data, err := json.Marshal(settingsFile{ContextGrid: "compact"})
	if err != nil || string(data) != `{"contextGrid":"compact"}` {
		t.Errorf("json = %s, %v", data, err)
	}
}

func TestQuotaProviderSettingsSurviveRewrite(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")
	on := true

	err := writeSettings(path, settingsFile{
		QuotaAnthropic: &on, QuotaOpenRouter: &on, QuotaKimi: &on, QuotaCommandCode: &on,
	})
	if err != nil {
		t.Fatal(err)
	}

	got := readSettings(path)
	if got.QuotaAnthropic == nil || !*got.QuotaAnthropic || got.QuotaOpenRouter == nil || !*got.QuotaOpenRouter ||
		got.QuotaKimi == nil || got.QuotaCommandCode == nil {
		t.Fatalf("provider settings lost: %+v", got)
	}
}

func TestGitIntervalDefaultsAndFollowsTheSetting(t *testing.T) {
	if got := (settingsFile{}).gitInterval(); got != 3*time.Second {
		t.Errorf("default git interval = %v, want 3s", got)
	}

	if got := (settingsFile{GitSeconds: 9}).gitInterval(); got != 9*time.Second {
		t.Errorf("git interval = %v, want 9s", got)
	}

	if got := (settingsFile{GitSeconds: -1}).gitInterval(); got != 3*time.Second {
		t.Errorf("a negative interval = %v, want the default", got)
	}
}

func TestReadSettingsOfABrokenFileIsTheDefaults(t *testing.T) {
	path := filepath.Join(t.TempDir(), "settings.json")

	err := writeSettings(path, settingsFile{ToolLines: 5})
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte("{broken"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	if got := readSettings(path); !reflect.DeepEqual(got, settingsFile{}) {
		t.Errorf("broken file = %+v, want the defaults", got)
	}
}
