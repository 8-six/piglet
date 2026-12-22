package background

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/background/settings"
)

func TestSettingsPage_WritesTheGlobalFile(t *testing.T) {
	page := settingsPage("/a")
	if page.File != settings.GlobalPath("/a") || len(page.Groups[0].Fields) != 3 {
		t.Errorf("page = %+v", page)
	}
}
