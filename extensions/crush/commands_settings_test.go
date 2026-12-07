package crush

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
)

// picked is the host's reply to a select dialog that chose label.
func picked(t *testing.T, label string) string {
	t.Helper()

	data, err := json.Marshal(map[string]any{"result": map[string]any{"ok": true, "selected": label}})
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func TestSettingsShortcutStepsTheChosenSetting(t *testing.T) {
	h, _ := session(t, hosttest.Options{})
	path := settingsPath()

	labels := settingLabels(settingsFile{})
	h.Queued["ui.select"] = []string{picked(t, labels[0]), `{"result":{"ok":false}}`}

	if res := h.Shortcut("ctrl+,"); res.Error != nil {
		t.Fatalf("shortcut failed: %s", res.Error.Message)
	}

	if got := readSettings(path).ToolLines; got != 15 {
		t.Errorf("tool lines = %d, want the first setting stepped from 10 to 15", got)
	}

	selects := h.Called("ui.select")
	if len(selects) != 2 || !strings.Contains(string(selects[1].Args), "Tool card lines: 15") {
		t.Errorf("select calls = %+v, want the picker shown again with the new value", selects)
	}
}

func TestSettingsShortcutLeavesTheFileAloneWhenClosed(t *testing.T) {
	h, _ := session(t, hosttest.Options{})
	h.Answers["ui.select"] = `{"result":{"ok":false}}`

	h.Shortcut("ctrl+,")

	_, err := os.Stat(settingsPath())
	if !os.IsNotExist(err) {
		t.Errorf("settings file = %v, want none written for a closed picker", err)
	}
}

func TestSettingsShortcutListsThemWithoutAUI(t *testing.T) {
	h, _ := session(t, hosttest.Options{NoUI: true})

	if res := h.Shortcut("ctrl+,"); res.Error != nil {
		t.Fatalf("shortcut failed: %s", res.Error.Message)
	}

	notes := h.Called("ui.notify")
	if len(notes) != 1 || !strings.Contains(string(notes[0].Args), filepath.Join("pig-crush", "settings.json")) ||
		!strings.Contains(string(notes[0].Args), "Tool card lines: 10") {
		t.Fatalf("notify calls = %+v, want the file and the settings", notes)
	}
}
