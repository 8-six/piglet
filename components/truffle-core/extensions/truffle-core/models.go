package trufflecore

import (
	"cmp"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/8-six/truffle/extensions/pig-kit/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// modelsLife is how long the list of available models is reused before the registry is asked again.
const modelsLife = time.Minute

// modelsCache keeps the registry's available models for one agent directory. Reading the registry costs a round trip
// per provider, each carrying every model, so it happens in the background: nothing waits for the list.
type modelsCache struct {
	mu      sync.Mutex
	dir     string
	models  []modelEntry
	at      time.Time
	loading bool
}

// modelsListCache is this process's models cache; one process serves one agent directory.
var modelsListCache modelsCache //nolint:gochecknoglobals // shared cache

// list returns the models it holds for dir without waiting, nil before the first load. The caller must not modify the
// slice.
func (c *modelsCache) list(dir string) []modelEntry {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dir != dir {
		return nil
	}

	return c.models
}

// refresh runs load in the background when there is no list for dir yet or it is older than modelsLife, and then ready,
// unless load returned nil; a failed load is tried again on the next call.
func (c *modelsCache) refresh(dir string, load func() []modelEntry, ready func()) {
	c.mu.Lock()
	defer c.mu.Unlock()

	if c.dir != dir {
		c.dir, c.models, c.at = dir, nil, time.Time{}
	}

	if !c.loading && time.Since(c.at) > modelsLife {
		c.loading = true

		go c.fill(dir, load, ready)
	}
}

// fill stores what load returns, unless the cache moved to another directory meanwhile.
func (c *modelsCache) fill(dir string, load func() []modelEntry, ready func()) {
	models := load()

	c.mu.Lock()
	c.loading = false

	stored := models != nil && c.dir == dir
	if stored {
		c.models, c.at = models, time.Now()
	}
	c.mu.Unlock()

	if stored {
		ready()
	}
}

// thinkingLevels are PiG's levels from the lowest; the frontend sends the pick to PiG's own /thinking.
var thinkingLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh"} //nolint:gochecknoglobals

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

// modelFile is the current model and thinking level with the available models as far as they are loaded. The caller
// does not hold s.mu.
func (s *state) modelFile(ctx sdk.Context) *modelFile {
	dir, _ := sdk.AgentDir()
	available := modelsListCache.list(dir)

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

// refreshModels loads the model list when it is due and writes the live file again once it is there. It comes after a
// write: the registry calls would otherwise hold up the host calls of that write.
func (s *state) refreshModels(ctx sdk.Context) {
	dir, _ := sdk.AgentDir() // without an agent directory the list is cached under ""
	modelsListCache.refresh(dir, func() []modelEntry { return modelList(ctx) }, func() { s.write(ctx) })
}
