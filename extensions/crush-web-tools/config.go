package crushwebtools

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-web-tools/internal/search"
)

// config is the settings file. The zero value makes no network call: the tools stay off until Enabled is set.
type config struct {
	Enabled    bool                      `json:"enabled"`
	Backend    string                    `json:"backend"`
	MaxResults int                       `json:"maxResults"`
	SearXNGURL string                    `json:"searxngUrl"`
	Providers  map[string]providerConfig `json:"providers,omitempty"`
}

// providerConfig overrides the global settings for one provider; the zero value inherits everything.
type providerConfig struct {
	Enabled    *bool  `json:"enabled,omitempty"`
	Mode       string `json:"mode,omitempty"`
	Backend    string `json:"backend,omitempty"`
	MaxResults int    `json:"maxResults,omitempty"`
	SearXNGURL string `json:"searxngUrl,omitempty"`
}

// Modes of providerConfig.Mode.
const (
	modeAuto    = "auto" // provider-native when available, then the configured backend
	modeBackend = "backend"
	modeOff     = "off"
)

// resolved is the effective configuration of one provider.
type resolved struct {
	Provider       string
	Enabled        bool // the tools exist and may run for this provider
	BackendAllowed bool // the configured HTTP backend may be called
	Mode           string
	Backend        string
	MaxResults     int
	SearXNGURL     string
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

// resolve applies c and the provider's override to provider and validates the result.
func (c config) resolve(provider string) (resolved, error) {
	p := c.Providers[provider]
	res := resolved{
		Provider: provider, Mode: modeAuto, Backend: c.backend(), MaxResults: c.results(), SearXNGURL: c.SearXNGURL,
		Enabled: c.Enabled || provider == claudeProvider, BackendAllowed: c.Enabled,
	}

	err := validMode("providers."+provider+".mode", p.Mode)
	if err != nil {
		return res, err
	}

	if m := strings.ToLower(strings.TrimSpace(p.Mode)); m != "" {
		res.Mode = m
	}

	if b := strings.ToLower(strings.TrimSpace(p.Backend)); b != "" {
		res.Backend = b
	}

	if !slices.Contains(search.IDs(), res.Backend) {
		return res, fmt.Errorf("providers.%s.backend: %w %q", provider, search.ErrBackend, res.Backend)
	}

	if p.MaxResults > 0 {
		res.MaxResults = min(p.MaxResults, maxResults)
	}

	urlKey := "searxngUrl"

	if p.SearXNGURL != "" {
		res.SearXNGURL, urlKey = p.SearXNGURL, "providers."+provider+".searxngUrl"
	}

	if res.SearXNGURL != "" {
		err = validEndpoint(urlKey, res.SearXNGURL)
		if err != nil {
			return res, err
		}
	}

	if p.Enabled != nil {
		res.Enabled, res.BackendAllowed = *p.Enabled, *p.Enabled
	}

	if res.Mode == modeOff {
		res.Enabled = false
	}

	return res, nil
}

// ErrBadMode reports a provider mode other than auto, backend or off.
var ErrBadMode = errors.New("unknown mode")

// ErrBadEndpoint reports a SearXNG URL that is not an absolute http or https URL.
var ErrBadEndpoint = errors.New("invalid URL")

// validMode rejects a mode that is not empty, auto, backend or off; key names the setting in the error.
func validMode(key, mode string) error {
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case "", modeAuto, modeBackend, modeOff:
		return nil
	default:
		return fmt.Errorf("%s: %w %q (use auto, backend or off)", key, ErrBadMode, mode)
	}
}

// validEndpoint rejects a SearXNG URL that is not an absolute http or https URL.
func validEndpoint(key, raw string) error {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return fmt.Errorf("%s: %w %q (use an http or https URL)", key, ErrBadEndpoint, raw)
	}

	return nil
}

const (
	typeBool, typeInt, typeString = "bool", "int", "string"

	defaultResults = 5
	maxResults     = 20
	pageTitle      = "Web Tools"
	pageOrder      = 55 // after Checkpoints
)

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

// backendOf is the search backend res picks, with its key from PiG's credential store or the environment.
func backendOf(ctx sdk.Context, res resolved) search.Backend {
	b := search.Backend{ID: res.Backend}
	if b.ID == search.SearXNG {
		b.BaseURL = res.SearXNGURL
	}

	if key := ctx.ModelRegistry().GetApiKeyForProvider(b.ID); key != nil && *key != "" {
		b.Key = *key
	} else {
		b.Key = os.Getenv(keyEnv(b.ID))
	}

	return b
}

// resolvedFor reads the settings and resolves provider's effective configuration.
func resolvedFor(provider string) (resolved, error) {
	return loadConfig(configPath()).resolve(provider)
}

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
		_ = json.Unmarshal(data, &c) // malformed input keeps the zero value
	}

	return c
}

// pageProviders are the providers the settings page lists; the JSON file accepts any provider id.
var pageProviders = []string{"claude", "openai", "anthropic", "openrouter"} //nolint:gochecknoglobals // fixed row list

// settingsPage is the settings page of the file at file.
func settingsPage(file string) Tab {
	fields := []TabField{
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
	}

	groups := make([]TabGroup, 0, 1+len(pageProviders))
	groups = append(groups, TabGroup{Title: pageTitle, Fields: fields})

	for _, provider := range pageProviders {
		prefix := "providers." + provider + "."
		groups = append(groups, TabGroup{Title: "Provider: " + provider, Fields: []TabField{
			{
				Key: prefix + "enabled", Label: "Override enabled", Type: typeBool, Default: false,
				Help: "On enables this provider even while the global switch is off; off inherits the global switch.",
			},
			{
				Key: prefix + "mode", Label: "Mode", Type: typeString, Default: modeAuto,
				Help: "auto (provider-native when available, then the backend), backend, or off.",
			},
			{
				Key: prefix + "backend", Label: "Backend", Type: typeString, Default: "",
				Help: "Empty inherits the global backend; else brave, jina or searxng.",
			},
			{
				Key: prefix + "maxResults", Label: "Results", Type: typeInt, Min: 0, Max: maxResults, Default: 0,
				Help: "0 inherits the global count.",
			},
			{
				Key: prefix + "searxngUrl", Label: "SearXNG URL", Type: typeString, Default: "",
				Help: "Empty inherits the global URL.",
			},
		}})
	}

	return Tab{
		ID: "crush-web-tools", Title: pageTitle, Order: pageOrder, File: file,
		Note: "Saved to " + file + ". Keys come from PiG's credential store or the environment (" +
			strings.Join([]string{keyEnv(search.Brave), keyEnv(search.Jina), keyEnv(search.SearXNG)}, ", ") +
			"). On Claude models with crush-provider-claude's web tools on, Claude Code runs the calls itself before " +
			"the configured backend is tried.",
		Groups: groups,
	}
}
