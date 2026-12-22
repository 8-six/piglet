package pigquota

import (
	"context"
	"net/http"
	"strings"

	"github.com/8-six/truffle/extensions/pig-quota/providers"
	"github.com/8-six/truffle/extensions/pig-quota/providers/anthropic"
	"github.com/8-six/truffle/extensions/pig-quota/providers/codex"
	"github.com/8-six/truffle/extensions/pig-quota/providers/commandcode"
	"github.com/8-six/truffle/extensions/pig-quota/providers/grok"
	"github.com/8-six/truffle/extensions/pig-quota/providers/kimi"
	"github.com/8-six/truffle/extensions/pig-quota/providers/ollama"
	"github.com/8-six/truffle/extensions/pig-quota/providers/opencodego"
	"github.com/8-six/truffle/extensions/pig-quota/providers/openkodo"
	"github.com/8-six/truffle/extensions/pig-quota/providers/openrouter"
	"github.com/8-six/truffle/extensions/pig-quota/providers/synthetic"
	"github.com/8-six/truffle/extensions/pig-quota/providers/zai"
)

// source is one provider's fetcher with the setting that turns it on.
type source struct {
	id       string
	key      string // the setting's key in the settings file
	label    string
	enabled  func(quotaSettings) bool
	fetch    func(ctx context.Context, client *http.Client, token string) (*providers.Quota, error)
	unusable func(token string) bool
}

// sources lists every provider that can publish a quota, each off until its setting is on.
func sources() []source {
	return []source{
		{
			id: codex.Provider, key: "codex", label: "Codex",
			enabled: func(s quotaSettings) bool { return s.Codex }, fetch: codex.Fetch,
		},
		{
			id: openkodo.Provider, key: "openkodo", label: "OpenKodo", enabled: func(s quotaSettings) bool { return s.OpenKodo },
			fetch: openkodo.Fetch,
		},
		{
			id: openrouter.Provider, key: "openrouter", label: "OpenRouter",
			enabled: func(s quotaSettings) bool { return s.OpenRouter }, fetch: openrouter.Fetch,
		},
		{
			id: anthropic.Provider, key: "anthropic", label: "Anthropic", fetch: anthropic.Fetch,
			enabled:  func(s quotaSettings) bool { return s.Anthropic },
			unusable: func(token string) bool { return strings.HasPrefix(token, "sk-ant-api") },
		},
		{
			id: kimi.Provider, key: "kimi", label: "Kimi Code",
			enabled: func(s quotaSettings) bool { return s.Kimi }, fetch: kimi.Fetch,
		},
		{
			id: zai.Provider, key: "zai", label: "Z.ai",
			enabled: func(s quotaSettings) bool { return s.Zai }, fetch: zai.Fetch,
		},
		{
			id: synthetic.Provider, key: "synthetic", label: "Synthetic",
			enabled: func(s quotaSettings) bool { return s.Synthetic }, fetch: synthetic.Fetch,
		},
		{
			id: grok.Provider, key: "grok", label: "Grok", fetch: grok.Fetch,
			enabled:  func(s quotaSettings) bool { return s.Grok },
			unusable: func(token string) bool { return strings.HasPrefix(token, "xai-") },
		},
		{
			id: ollama.Provider, key: "ollama", label: "Ollama Cloud",
			enabled: func(s quotaSettings) bool { return s.Ollama }, fetch: ollama.Fetch,
		},
		{
			id: opencodego.Provider, key: "opencodeGo", label: "OpenCode Go",
			enabled: func(s quotaSettings) bool { return s.OpenCodeGo }, fetch: opencodego.Fetch,
		},
		{
			id: commandcode.Provider, key: "commandCode", label: "CommandCode",
			enabled: func(s quotaSettings) bool { return s.CommandCode }, fetch: commandcode.Fetch,
		},
	}
}
