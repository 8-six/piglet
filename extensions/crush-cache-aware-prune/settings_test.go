package crushcacheawareprune

import (
	"strings"
	"testing"
)

func TestSettingsPageCoversEveryOption(t *testing.T) {
	want := []string{
		"enabled", "strategies.dedupe", "strategies.dedupeTools", "strategies.superseded", "strategies.errors",
		"strategies.errorMinTurns", "protect.recentTurns", "protect.tools", "protect.paths", "protect.minTokens",
		"gate.horizon", "gate.margin", "gate.warmPrunes", "contextCap.enabled", "contextCap.maxTokens",
		"compress.enabled",
	}

	var got []string

	for _, g := range settingsPage("/x/prune.json").Groups {
		for _, f := range g.Fields {
			got = append(got, f.Key)

			if f.Help == "" || f.Default == nil {
				t.Errorf("%s needs a description and a default", f.Key)
			}
		}
	}

	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Errorf("keys = %v", got)
	}
}
