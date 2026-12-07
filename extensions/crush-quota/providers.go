package crushquota

import (
	"context"
	"net/http"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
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

// source is one provider's fetcher with the setting that turns it on. unusable, when set, recognises a credential the
// endpoint cannot take, so no request is made with it.
type source struct {
	id       string
	enabled  func(quotaSettings) bool
	fetch    func(ctx context.Context, client *http.Client, token string) (*providers.Quota, error)
	unusable func(token string) bool
}

// sources lists every provider that can publish a quota, each off until its setting is on.
func sources() []source {
	return []source{
		{id: codex.Provider, enabled: func(s quotaSettings) bool { return s.Fetch }, fetch: codex.Fetch},
		{id: openrouter.Provider, enabled: func(s quotaSettings) bool { return s.OpenRouter }, fetch: openrouter.Fetch},
		{
			id: anthropic.Provider, enabled: func(s quotaSettings) bool { return s.Anthropic }, fetch: anthropic.Fetch,
			unusable: func(token string) bool { return strings.HasPrefix(token, "sk-ant-api") },
		},
		{id: kimi.Provider, enabled: func(s quotaSettings) bool { return s.Kimi }, fetch: kimi.Fetch},
		{id: zai.Provider, enabled: func(s quotaSettings) bool { return s.Zai }, fetch: zai.Fetch},
		{id: synthetic.Provider, enabled: func(s quotaSettings) bool { return s.Synthetic }, fetch: synthetic.Fetch},
		{
			id: grok.Provider, enabled: func(s quotaSettings) bool { return s.Grok }, fetch: grok.Fetch,
			unusable: func(token string) bool { return strings.HasPrefix(token, "xai-") },
		},
		{id: ollama.Provider, enabled: func(s quotaSettings) bool { return s.Ollama }, fetch: ollama.Fetch},
		{id: opencodego.Provider, enabled: func(s quotaSettings) bool { return s.OpenCodeGo }, fetch: opencodego.Fetch},
		{id: commandcode.Provider, enabled: func(s quotaSettings) bool { return s.CommandCode }, fetch: commandcode.Fetch},
	}
}
