package pigquota

import (
	"testing"
)

func TestSettingsPage_HasOneToggleForEachSource(t *testing.T) {
	t.Parallel()

	page := settingsPage("/x/settings.json")
	if page.File != "/x/settings.json" || len(page.Groups[0].Fields) != len(sources()) {
		t.Errorf("page = %+v", page)
	}
}
