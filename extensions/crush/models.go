package crush

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// modelsLife is how long the list of available models is reused before the registry is asked again.
const modelsLife = time.Minute

// modelsCache keeps the registry's available models for one agent directory. PiG builds a new extension instance for
// each session and the registry state costs one host call per provider, so without the cache a new session's first
// live file would wait for the list again.
type modelsCache struct {
	mu     sync.Mutex
	dir    string
	models []modelEntry
	at     time.Time
}

// modelsListCache is this process's models cache; one process serves one agent directory.
//
//nolint:gochecknoglobals // shared across the extension instances of one process
var modelsListCache modelsCache

// list returns the available models for dir, asking the registry again when there is no list for it yet or it is
// older than modelsLife. It returns nil when the registry cannot be read. The caller must not modify the slice.
func (c *modelsCache) list(ctx sdk.Context, dir string) []modelEntry {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dir != dir || c.models == nil || time.Since(c.at) > modelsLife {
		c.dir, c.models, c.at = dir, modelList(ctx), time.Now()
	}

	return c.models
}

// thinkingLevels are PiG's levels from the lowest; the frontend sends the pick to PiG's own /thinking.
//
//nolint:gochecknoglobals // read-only table
var thinkingLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh"}

// modelFile is the `models` object of the live file, read by frontend/modelpicker.List.
type modelFile struct {
	Current   string       `json:"current,omitempty"`
	Default   string       `json:"default,omitempty"`
	Thinking  string       `json:"thinking,omitempty"`
	Levels    []string     `json:"levels,omitempty"`
	Available []modelEntry `json:"available,omitempty"`
	Pinned    []string     `json:"pinned,omitempty"`
}

type modelEntry struct {
	Provider      string `json:"provider"`
	ID            string `json:"id"`
	Name          string `json:"name,omitempty"`
	ProviderName  string `json:"providerName,omitempty"`
	ContextWindow int    `json:"contextWindow,omitempty"`
	Reasoning     bool   `json:"reasoning,omitempty"`
}

// entryOf reads a model object of PiG's registry; ok is false for one without a provider or an id.
func entryOf(model map[string]any) (entry modelEntry, ok bool) {
	entry = modelEntry{
		Provider: value.As[string](model["provider"]), ID: value.As[string](model["id"]),
		Name: value.As[string](model["name"]),
	}
	switch n := model["contextWindow"].(type) {
	case float64:
		entry.ContextWindow = int(n)
	case int:
		entry.ContextWindow = n
	default:
	}

	reasoning, _ := model["reasoning"].(bool)
	entry.Reasoning = reasoning

	return entry, entry.Provider != "" && entry.ID != ""
}

// modelList is the models the registry offers, sorted by provider and name; nil when it cannot be read.
func modelList(ctx sdk.Context) []modelEntry {
	available, err := ctx.ModelRegistry().GetAvailable()
	if err != nil {
		return nil
	}

	entries := make([]modelEntry, 0, len(available))

	names := map[string]string{}

	for _, model := range available {
		if entry, ok := entryOf(model); ok {
			name, seen := names[entry.Provider]
			if !seen {
				name, _ = ctx.ModelRegistry().GetProviderDisplayName(entry.Provider)
				names[entry.Provider] = name
			}

			entry.ProviderName = name
			entries = append(entries, entry)
		}
	}

	slices.SortFunc(entries, func(a, b modelEntry) int {
		return cmp.Or(cmp.Compare(a.Provider, b.Provider), cmp.Compare(strings.ToLower(cmp.Or(a.Name, a.ID)),
			strings.ToLower(cmp.Or(b.Name, b.ID))))
	})

	return entries
}

// modelFile is the current model and thinking level with the available models, which are asked for again after
// modelsLife. The caller does not hold s.mu.
func (s *state) modelFile(ctx sdk.Context) *modelFile {
	dir, _ := sdk.AgentDir()
	available := modelsListCache.list(ctx, dir)

	file := &modelFile{Current: ctx.ModelQualified(), Available: available}

	settings, err := ctx.GetSettings()
	if err == nil {
		file.Default = defaultModel(settings)
	}

	level, err := ctx.GetThinkingLevel()
	if err == nil {
		file.Thinking = level
	}

	current := slices.IndexFunc(available, func(m modelEntry) bool { return m.Provider+"/"+m.ID == file.Current })
	if current >= 0 && available[current].Reasoning {
		file.Levels = thinkingLevels
	}

	return file
}

// defaultModel is the saved provider-qualified default, when both settings are present.
func defaultModel(settings sdk.Settings) string {
	provider, model := value.As[string](settings["defaultProvider"]), value.As[string](settings["defaultModel"])
	if provider == "" || model == "" {
		return ""
	}

	return provider + "/" + model
}
