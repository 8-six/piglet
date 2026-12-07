package crushwebtools

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-web-tools/internal/search"
)

func TestLoadConfigDefaultsToOffAndBrave(t *testing.T) {
	c := loadConfig(filepath.Join(t.TempDir(), "missing.json"))
	if c.Enabled || c.backend() != search.Brave || c.results() != defaultResults {
		t.Errorf("defaults = %+v", c)
	}

	path := filepath.Join(t.TempDir(), "web-tools.json")

	err := os.WriteFile(path, []byte(`{"enabled":true,"backend":"SearXNG","maxResults":99}`), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	c = loadConfig(path)
	if !c.Enabled || c.backend() != search.SearXNG || c.results() != maxResults {
		t.Errorf("file = %+v", c)
	}
}

func TestSettingsPageDefaultsMatchTheZeroConfig(t *testing.T) {
	page := settingsPage("/x/web-tools.json")

	for _, f := range page.Groups[0].Fields {
		if enabled, ok := f.Default.(bool); f.Key == "enabled" && (!ok || enabled) {
			t.Errorf("enabled defaults to %v; the zero config is off", f.Default)
		}
	}

	if page.File != "/x/web-tools.json" || page.Title != pageTitle {
		t.Errorf("page = %+v", page)
	}
}
