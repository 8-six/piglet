package agents

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-durable/internal/settings"
)

func TestSettingsPages_HaveUniqueKeys(t *testing.T) {
	for _, page := range []Tab{settingsPage("/a"), permissionSettingsPage("/b")} {
		seen := map[string]bool{}

		for _, group := range page.Groups {
			for _, field := range group.Fields {
				if seen[field.Key] || field.Help == "" {
					t.Errorf("%s: field %q", page.ID, field.Key)
				}

				seen[field.Key] = true
			}
		}

		if page.File == "" || len(seen) == 0 {
			t.Errorf("page = %+v", page)
		}
	}

	if got := modesGroup(settings.Defaults()).Fields[1].Default; got != settings.Defaults().CycleKey {
		t.Errorf("cycle key default = %v", got)
	}
}
