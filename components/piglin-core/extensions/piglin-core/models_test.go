package piglincore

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

func TestModelsCache_LoadsInTheBackground(t *testing.T) {
	t.Parallel()

	var c modelsCache

	release, ready := make(chan struct{}), make(chan struct{})
	load := func() []modelEntry {
		<-release

		return []modelEntry{{Provider: "p", ID: "m"}}
	}

	c.refresh("d", load, func() { close(ready) })

	if got := c.list("d"); got != nil {
		t.Fatalf("list before the load = %+v", got)
	}

	c.refresh("d", load, func() { t.Error("a second load started") })
	close(release)
	<-ready

	if got := c.list("d"); len(got) != 1 || c.list("other") != nil {
		t.Errorf("list after the load = %+v", got)
	}
}

func TestModelsCache_RetriesAFailedLoad(t *testing.T) {
	t.Parallel()

	var c modelsCache

	c.dir, c.loading = "d", true
	c.fill("d", func() []modelEntry { return nil }, func() { t.Error("ready after a failed load") })

	if c.loading || !c.at.IsZero() {
		t.Errorf("cache = %+v", &c)
	}
}

func TestCurrentEntry_NamesTheProvider(t *testing.T) {
	t.Parallel()

	got := currentEntry(&sdk.ModelInfo{ID: "m", Name: "M", Provider: "openai", ContextWindow: 10, Reasoning: true})
	if got != (modelEntry{
		Provider: "openai", ID: "m", Name: "M", ProviderName: "OpenAI", ContextWindow: 10, Reasoning: true,
	}) {
		t.Errorf("entry = %+v", got)
	}
}

func TestModelFile_OffersTheCurrentModelUntilTheListIsAsked(t *testing.T) {
	t.Parallel()

	var file modelFile

	file.offer(nil, &sdk.ModelInfo{Provider: "p", ID: "now"})

	if !file.Partial || len(file.Available) != 1 || file.Available[0].ID != "now" {
		t.Errorf("before the list: %+v", file)
	}

	file.offer([]modelEntry{{Provider: "p", ID: "a"}, {Provider: "p", ID: "b"}}, nil)

	if file.Partial || len(file.Available) != 2 {
		t.Errorf("with the list: %+v", file)
	}
}
