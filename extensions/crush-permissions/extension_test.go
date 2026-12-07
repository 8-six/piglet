package crushpermissions

import "testing"

func TestSettingsPageDefaultsKeepTheGateOff(t *testing.T) {
	page := settingsPage("/x/permissions.json")
	if page.File != "/x/permissions.json" || page.ID != "crush-permissions" || len(page.Groups) != 1 {
		t.Fatalf("page = %+v", page)
	}

	for _, field := range page.Groups[0].Fields {
		if field.Key == "enabled" && field.Default != any(false) {
			t.Errorf("enabled defaults to %v, want off", field.Default)
		}
	}
}
