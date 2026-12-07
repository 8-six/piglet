package crushquota

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers/anthropic"
	"github.com/8-six/pig-crush/extensions/crush-quota/providers/codex"
	"github.com/8-six/pig-crush/extensions/crush-quota/providers/commandcode"
	"github.com/8-six/pig-crush/extensions/crush-quota/providers/grok"
	"github.com/8-six/pig-crush/extensions/crush-quota/providers/kimi"
	"github.com/8-six/pig-crush/extensions/crush-quota/providers/ollama"
	"github.com/8-six/pig-crush/extensions/crush-quota/providers/opencodego"
	"github.com/8-six/pig-crush/extensions/crush-quota/providers/openrouter"
	"github.com/8-six/pig-crush/extensions/crush-quota/providers/synthetic"
	"github.com/8-six/pig-crush/extensions/crush-quota/providers/zai"
)

func TestSourcesAreUniqueAndDisabledByDefault(t *testing.T) {
	seen := map[string]bool{}
	for _, src := range sources() {
		if src.id == "" || seen[src.id] {
			t.Errorf("duplicate or empty provider: %q", src.id)
		}

		seen[src.id] = true
		if src.enabled(quotaSettings{}) {
			t.Errorf("%s enabled by default", src.id)
		}
	}

	if len(seen) == 0 {
		t.Fatal("no providers")
	}
}

func TestEachSourceFollowsItsOwnSetting(t *testing.T) {
	tests := map[string]quotaSettings{
		codex.Provider:       {Fetch: true},
		openrouter.Provider:  {OpenRouter: true},
		anthropic.Provider:   {Anthropic: true},
		kimi.Provider:        {Kimi: true},
		zai.Provider:         {Zai: true},
		synthetic.Provider:   {Synthetic: true},
		grok.Provider:        {Grok: true},
		ollama.Provider:      {Ollama: true},
		opencodego.Provider:  {OpenCodeGo: true},
		commandcode.Provider: {CommandCode: true},
	}

	for _, src := range sources() {
		own, ok := tests[src.id]
		if !ok {
			t.Fatalf("provider %q has no settings case", src.id)
		}

		for id, settings := range tests {
			if got := src.enabled(settings); got != (id == src.id) {
				t.Errorf("%s enabled by the %s setting = %v", src.id, id, got)
			}
		}

		if !src.enabled(own) {
			t.Errorf("%s ignores its own setting", src.id)
		}
	}
}
