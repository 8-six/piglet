package crushbash

import (
	"path/filepath"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/settings"
)

func TestSettingsPageFieldsMatchTheDefaults(t *testing.T) {
	page := settingsPage("/agent")

	if page.ID != "crush-bg-tasks" || page.File != filepath.Join("/agent", "pig-crush", "bash.json") {
		t.Fatalf("page = %+v, want the background tasks page over the global file", page)
	}

	defaults := settings.Defaults()
	want := map[string]any{
		"foregroundTimeout": defaults.ForegroundTimeout,
		"notifyTurn":        defaults.NotifyTurn,
		"keepFinished":      defaults.KeepFinished,
	}

	fields := page.Groups[0].Fields
	if len(fields) != len(want) {
		t.Fatalf("fields = %+v, want %d", fields, len(want))
	}

	for _, f := range fields {
		if f.Default != want[f.Key] {
			t.Errorf("field %s defaults to %v, want %v", f.Key, f.Default, want[f.Key])
		}

		if f.Type == "int" && (f.Min < 1 || f.Max <= f.Min) {
			t.Errorf("field %s range %d..%d is empty", f.Key, f.Min, f.Max)
		}
	}
}
