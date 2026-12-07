package crushwebtools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-web-tools/internal/search"
)

// config is the settings file. The zero value makes no network call: the tools stay off until Enabled is set.
type config struct {
	Enabled    bool   `json:"enabled"`
	Backend    string `json:"backend"`
	MaxResults int    `json:"maxResults"`
	SearXNGURL string `json:"searxngUrl"`
}

// backend is the search backend the settings pick, Brave when unset.
func (c config) backend() string {
	b := strings.ToLower(strings.TrimSpace(c.Backend))
	if b == "" {
		return search.Brave
	}

	return b
}

// results is how many results a search keeps when the call does not say.
func (c config) results() int {
	if c.MaxResults <= 0 {
		return defaultResults
	}

	return min(c.MaxResults, maxResults)
}

const (
	typeBool, typeInt, typeString = "bool", "int", "string"

	defaultResults = 5
	maxResults     = 20
	pageTitle      = "Web Tools"
	pageOrder      = 55 // after Checkpoints
)

// configPath is the settings file under the agent directory, "" when it is unknown.
func configPath() string {
	dir, err := sdk.AgentDir()
	if err != nil || dir == "" {
		return ""
	}

	return filepath.Join(dir, "pig-crush", "web-tools.json")
}

// loadConfig reads the settings file; a missing or broken file is the zero value.
func loadConfig(path string) config {
	var c config

	if path == "" {
		return c
	}

	data, err := os.ReadFile(path) //nolint:gosec // pig-crush's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &c)
	}

	return c
}

// keyEnv is the environment variable that holds a backend's key when PiG's credential store has none.
func keyEnv(id string) string {
	switch id {
	case search.Brave:
		return "BRAVE_SEARCH_API_KEY"
	case search.Jina:
		return "JINA_API_KEY"
	case search.SearXNG:
		return "SEARXNG_API_KEY"
	default:
		return ""
	}
}

// backendOf is the search backend c picks, with its key from PiG's credential store or the environment. The key is used
// for the one request and never written anywhere.
func backendOf(ctx sdk.Context, c config) search.Backend {
	b := search.Backend{ID: c.backend()}
	if b.ID == search.SearXNG {
		b.BaseURL = c.SearXNGURL
	}

	if key := ctx.ModelRegistry().GetApiKeyForProvider(b.ID); key != nil && *key != "" {
		b.Key = *key
	} else {
		b.Key = os.Getenv(keyEnv(b.ID))
	}

	return b
}

// announcer publishes the settings page at session start and whenever the crush extension asks for the pages again.
func announcer() sdk.EventFunc {
	var once sync.Once

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		path := configPath()
		if path == "" {
			return nil, nil
		}

		page := settingsPage(path)

		once.Do(func() {
			_, _ = ctx.Events().On(SettingsRequest, func(ctx sdk.Context, _ any) error {
				return ctx.Events().Emit(SettingsChannel, page)
			})
		})

		_ = ctx.Events().Emit(SettingsChannel, page)

		return nil, nil
	}
}

func settingsPage(file string) Tab {
	return Tab{
		ID: "crush-web-tools", Title: pageTitle, Order: pageOrder, File: file,
		Note: "Saved to " + file + ". Keys come from PiG's credential store or the environment (" +
			strings.Join([]string{keyEnv(search.Brave), keyEnv(search.Jina), keyEnv(search.SearXNG)}, ", ") +
			"). On Claude models with crush-claude-agent's web tools on, Claude Code runs the calls itself.",
		Groups: []TabGroup{{Title: pageTitle, Fields: []TabField{
			{
				Key: "enabled", Label: "Web search and fetch", Type: typeBool, Default: false,
				Help: "Give every model web_search and web_fetch. Off makes no network call.",
			},
			{
				Key: "backend", Label: "Search backend", Type: typeString, Default: search.Brave,
				Help: strings.Join(search.IDs(), ", ") + ". Only backends that answer a GET are offered.",
			},
			{
				Key: "maxResults", Label: "Results", Type: typeInt, Min: 1, Max: maxResults, Default: defaultResults,
				Help: "How many results a search returns when the model does not say.",
			},
			{
				Key: "searxngUrl", Label: "SearXNG URL", Type: typeString, Default: "",
				Help: "Your SearXNG instance, such as https://searx.example.org.",
			},
		}}},
	}
}
