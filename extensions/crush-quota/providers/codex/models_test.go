package codex

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

func TestExtendedModels(t *testing.T) {
	byName := map[string]providers.ModelLimit{}
	for _, m := range parsed(t, "usage_extended.json").Models {
		byName[m.Model] = m
	}

	astra, mini, review := byName["gpt-6-astra"], byName["gpt-6-mini"], byName["Code review"]

	if astra.Status != "unavailable" || astra.AvailableAt != 1_796_700_000 {
		t.Errorf("astra = %+v", astra)
	}

	if mini.Status != "available" || len(mini.Windows) != 1 || mini.Windows[0].Used != 55 {
		t.Errorf("mini = %+v", mini)
	}

	if len(review.Windows) != 1 || review.Windows[0].Label != "Weekly" {
		t.Errorf("review = %+v", review)
	}
}
