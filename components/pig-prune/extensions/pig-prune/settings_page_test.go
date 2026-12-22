package pigprune

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

//nolint:cyclop // walks the settings groups
func TestSettingsPage_ListsEveryField(t *testing.T) {
	t.Parallel()

	page := settingsPage("/agent/prune.json")
	if page.ID != "pig-prune" || page.Title != "Pruning" || page.File != "/agent/prune.json" {
		t.Fatalf("page = %+v", page)
	}

	keys := map[string]TabField{}

	for _, group := range page.Groups {
		for _, field := range group.Fields {
			keys[field.Key] = field
			if field.Help == "" || field.Default == nil {
				t.Errorf("field %s incomplete: %+v", field.Key, field)
			}
		}
	}

	if len(keys) != 17 {
		t.Fatalf("page fields = %d, want 17", len(keys))
	}

	if !strings.Contains(keys["protect.tools"].Help, "agent") ||
		!strings.Contains(keys["protect.tools"].Help, engine.CompressTool) {
		t.Errorf("protect tools help = %q", keys["protect.tools"].Help)
	}

	if keys["contextCap.maxTokens"].Default != 0 || !strings.Contains(keys["contextCap.maxTokens"].Help, "reserve") {
		t.Errorf("cap tokens field = %+v", keys["contextCap.maxTokens"])
	}
}
