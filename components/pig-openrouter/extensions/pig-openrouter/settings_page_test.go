package pigopenrouter

import "testing"

func TestSettingsPage_EditsTheFile(t *testing.T) {
	t.Parallel()

	page := settingsPage("/x/settings.json")
	if page.File != "/x/settings.json" || len(page.Groups) != 1 || len(page.Groups[0].Fields) != 3 {
		t.Errorf("settingsPage() = %+v", page)
	}
}
