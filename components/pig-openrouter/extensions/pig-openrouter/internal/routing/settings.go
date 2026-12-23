package routing

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/8-six/piglin/extensions/pig-kit/atomicfile"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
)

// Settings is the settings file.
type Settings struct {
	// Routing is the rule of every model, and Models has the rules of single ones by their OpenRouter id.
	Routing Rule            `json:"routing"`
	Models  map[string]Rule `json:"models"`
	// Read allows reading the account and the providers, and Warnings the notices about them. Nil is on.
	Read     *bool `json:"read"`
	Warnings *bool `json:"warnings"`
	// LowBalance is the balance in USD under which a notice shows, nil for [DefaultLowBalance].
	LowBalance *float64 `json:"lowBalance"`
}

// DefaultLowBalance is in USD.
const DefaultLowBalance = 5

// Reads reports whether OpenRouter may be asked about the account and the providers.
func (s *Settings) Reads() bool { return s.Read == nil || *s.Read }

// Warns reports whether notices show.
func (s *Settings) Warns() bool { return s.Warnings == nil || *s.Warnings }

// Low is the balance in USD under which a notice shows.
func (s *Settings) Low() float64 {
	if s.LowBalance == nil {
		return DefaultLowBalance
	}

	return *s.LowBalance
}

// For is the rule that applies to model.
func (s *Settings) For(model string) Rule {
	own := s.Models[api.BaseModel(model)]

	return s.Routing.Over(&own)
}

// Any reports whether some rule says something.
func (s *Settings) Any() bool {
	if !s.Routing.Empty() {
		return true
	}

	for _, rule := range s.Models {
		if !rule.Empty() {
			return true
		}
	}

	return false
}

// Load reads the settings file at path; a missing one is the defaults.
func Load(path string) (Settings, error) {
	var out Settings

	data, err := os.ReadFile(path) //nolint:gosec // the extension's own settings file
	if errors.Is(err, fs.ErrNotExist) {
		return out, nil
	}

	if err != nil {
		return out, fmt.Errorf("read the OpenRouter settings: %w", err)
	}

	err = json.Unmarshal(data, &out)
	if err != nil {
		return Settings{}, fmt.Errorf("%s: %w: %w", path, atomicfile.ErrBroken, err)
	}

	return out, nil
}

// SaveRule replaces the rule of model, or of every model for "", in the file at path and keeps its other keys. A file
// that cannot be read is left alone.
func SaveRule(path, model string, rule Rule) error {
	settings, err := Load(path)
	if err != nil {
		return err
	}

	doc := map[string]json.RawMessage{}

	data, err := os.ReadFile(path) //nolint:gosec // the extension's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &doc) // Load has read it
	}

	key, value := "routing", any(rule)

	if model != "" {
		if settings.Models == nil {
			settings.Models = map[string]Rule{}
		}

		settings.Models[api.BaseModel(model)] = rule
		if rule.Empty() {
			delete(settings.Models, api.BaseModel(model))
		}

		key, value = "models", settings.Models
	}

	doc[key], err = json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode the rule: %w", err)
	}

	data, err = json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the OpenRouter settings: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(path), dirMode)
	if err != nil {
		return fmt.Errorf("make the settings directory: %w", err)
	}

	return atomicfile.Write(path, append(data, '\n'), fileMode)
}

const (
	dirMode  = 0o700
	fileMode = 0o600
)
