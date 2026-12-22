package trufflecore

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestEntryOf_NeedsProviderAndID(t *testing.T) {
	t.Parallel()

	entry, ok := entryOf(map[string]any{"provider": "p", "id": "m", "contextWindow": 10.0, "reasoning": true})
	if !ok || entry.ContextWindow != 10 || !entry.Reasoning {
		t.Errorf("entry = %+v %v", entry, ok)
	}

	if _, ok := entryOf(map[string]any{"id": "m"}); ok {
		t.Error("a model without a provider is left out")
	}
}

func TestDefaultModel_NeedsBothSettings(t *testing.T) {
	t.Parallel()

	if got := defaultModel(sdk.Settings{"defaultProvider": "p", "defaultModel": "m"}); got != "p/m" {
		t.Errorf("default = %q", got)
	}

	if got := defaultModel(sdk.Settings{"defaultModel": "m"}); got != "" {
		t.Errorf("default = %q", got)
	}
}
