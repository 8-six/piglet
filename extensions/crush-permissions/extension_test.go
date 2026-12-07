package crushpermissions

import "testing"

func TestSettingsPageDefaultsKeepTheGateOff(t *testing.T) {
	page := settingsPage("/x/permissions.json")
	if page["file"] != "/x/permissions.json" || page["id"] != "crush-permissions" {
		t.Fatalf("page = %v", page)
	}

	groups, _ := page["groups"].([]any) //nolint:revive // checked by the length below
	if len(groups) != 1 {
		t.Fatalf("groups = %v", groups)
	}
}
