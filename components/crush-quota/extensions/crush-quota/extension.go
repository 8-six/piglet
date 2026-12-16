// Package crushquota is the crush-quota extension of pig-crush: provider usage, published on the pig-crush:quota event.
package crushquota

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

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

// quotaFetch requests one provider's usage asynchronously, at most once per interval when enabled for the active model.
type quotaFetch struct {
	ext *sdk.Extension
	src source

	mu       sync.Mutex // guards schedule and pending
	schedule Schedule
	pending  *providers.Quota // a result whose publication failed, tried again at the next event
}

// Refresh is the handler of the events that may call for a fetch.
func (f *quotaFetch) Refresh(ctx sdk.Context, _ map[string]any) (any, error) {
	cfg := readQuotaSettings()

	if !f.src.enabled(cfg) || ctx.ModelProvider() != f.src.id {
		f.mu.Lock()
		f.schedule.Reset()
		f.mu.Unlock()

		return nil, nil //nolint:nilnil // PiG's handler signature
	}

	f.republish()

	f.mu.Lock()
	start := f.schedule.Begin(time.Now(), cfg.Interval())
	f.mu.Unlock()

	if !start {
		return nil, nil //nolint:nilnil // PiG's handler signature
	}

	key := ctx.ModelRegistry().GetApiKeyForProvider(f.src.id)
	if key == nil || *key == "" || (f.src.unusable != nil && f.src.unusable(*key)) {
		f.finish(nil)

		return nil, nil //nolint:nilnil // PiG's handler signature
	}

	go f.run(*key)

	return nil, nil //nolint:nilnil // PiG's handler signature
}

const fetchTimeout = 15 * time.Second

// run fetches with a timeout and finishes with the result; a failed fetch publishes nothing, so the last figures stay.
func (f *quotaFetch) run(token string) {
	reqCtx, cancel := context.WithTimeout(context.Background(), fetchTimeout)
	defer cancel()

	q, err := f.src.fetch(reqCtx, nil, token)
	if err != nil {
		q = nil // no data: the last published figures stay
	}

	f.finish(q)
}

// finish frees the schedule for the next interval and publishes q when there is one.
func (f *quotaFetch) finish(q *providers.Quota) {
	f.mu.Lock()
	f.schedule.End()
	f.mu.Unlock()

	f.publish(q)
}

// publish emits q on the quota channel; when the event bus refuses it, q is kept to be tried again at the next event.
func (f *quotaFetch) publish(q *providers.Quota) {
	if q == nil {
		return
	}

	if f.ext.Events().Emit(providers.Channel, q) != nil {
		f.mu.Lock()
		f.pending = q
		f.mu.Unlock()
	}
}

// republish tries again to publish a result whose publication failed. It leaves a running fetch alone.
func (f *quotaFetch) republish() {
	f.mu.Lock()
	q := f.pending
	f.pending = nil
	f.mu.Unlock()

	if q != nil {
		f.publish(q)
	}
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("crush-quota")

	fetchers := make([]*quotaFetch, 0, len(sources()))

	for _, src := range sources() {
		fetchers = append(fetchers, &quotaFetch{ext: e, src: src})
	}

	e.OnSessionStart(func(ctx sdk.Context, data map[string]any) (any, error) {
		for _, fetch := range fetchers {
			_, _ = fetch.Refresh(ctx, data) // the next event fetches again
		}

		return nil, nil //nolint:nilnil // PiG handler
	})

	for _, event := range []string{sdk.EventModelSelect, sdk.EventAgentStart, sdk.EventAgentEnd} {
		for _, fetch := range fetchers {
			e.OnEvent(event, fetch.Refresh)
		}
	}

	return e
}

// source is one provider's fetcher with the setting that turns it on.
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

// Schedule decides when to fetch: once per interval, never two at once. The zero value is ready; the caller guards it.
type Schedule struct {
	last time.Time
	busy bool
}

// Begin reports whether a fetch should start at now, and if so marks one running.
func (s *Schedule) Begin(now time.Time, interval time.Duration) bool {
	if s.busy || (!s.last.IsZero() && now.Sub(s.last) < interval) {
		return false
	}

	s.busy, s.last = true, now

	return true
}

// End marks the fetch finished.
func (s *Schedule) End() { s.busy = false }

// Reset forgets the last fetch, so the next Begin starts one (a provider switch).
func (s *Schedule) Reset() { s.last = time.Time{} }

const (
	// MinInterval is the shortest time between fetches, whatever the setting says.
	MinInterval = time.Minute
	// DefaultInterval is the time between fetches unless the setting says otherwise.
	DefaultInterval = 5 * time.Minute
)

// Interval is the setting's minutes as a duration: the default for 0, never under MinInterval.
func Interval(minutes int) time.Duration {
	if minutes <= 0 {
		return DefaultInterval
	}

	return max(time.Duration(minutes)*time.Minute, MinInterval)
}

// quotaSettings defaults to no network when a file or key is missing or zero.
type quotaSettings struct {
	Fetch       bool `json:"quotaFetch"`
	OpenRouter  bool `json:"quotaOpenRouter"`
	Anthropic   bool `json:"quotaAnthropic"`
	Kimi        bool `json:"quotaKimi"`
	Zai         bool `json:"quotaZai"`
	Synthetic   bool `json:"quotaSynthetic"`
	Grok        bool `json:"quotaGrok"`
	Ollama      bool `json:"quotaOllama"`
	OpenCodeGo  bool `json:"quotaOpenCodeGo"`
	CommandCode bool `json:"quotaCommandCode"`
	Minutes     int  `json:"quotaMinutes"`
}

// Interval is the time between two fetches of one provider: the quotaMinutes setting, or the default when it is unset
// or below the minimum.
func (q quotaSettings) Interval() time.Duration { return Interval(q.Minutes) }

// settingsPath is the settings file, "" when the agent directory is unknown.
func settingsPath() string {
	dir, err := sdk.AgentDir()
	if err != nil || dir == "" {
		return ""
	}

	return filepath.Join(dir, "pig-crush", "settings.json")
}

// readQuotaSettings returns the settings of the settings file; a missing or broken file is the defaults.
func readQuotaSettings() quotaSettings {
	path := settingsPath()
	if path == "" {
		return quotaSettings{}
	}

	return readQuotaSettingsAt(path)
}

// readQuotaSettingsAt reads the settings file at path; a missing or broken file gives the defaults.
func readQuotaSettingsAt(path string) quotaSettings {
	var q quotaSettings

	data, err := os.ReadFile(path) //nolint:gosec // pig-crush's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &q) // malformed input keeps the zero value
	}

	return q
}
