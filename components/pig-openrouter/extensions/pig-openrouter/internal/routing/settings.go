package routing

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"strings"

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

// For is the rule that applies to model. A rule under a routing variant, such as a/b:nitro, goes over the one of a/b.
func (s *Settings) For(model string) Rule {
	base := api.BaseModel(model)
	own := s.Models[base]
	rule := s.Routing.Over(&own)

	if variant, has := s.Models[model]; has && model != base {
		rule = rule.Over(&variant)
	}

	return rule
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

// SaveRule applies edit to the rule of model, or of every model for "", as the file at path has it now, and returns the
// settings as saved. The file keeps its other keys, those of the rule too. A file that cannot be read is left alone.
func SaveRule(path, model string, edit func(*Rule)) (Settings, error) {
	settings, err := Load(path)
	if err != nil {
		return Settings{}, err
	}

	doc := map[string]json.RawMessage{}

	data, err := os.ReadFile(path) //nolint:gosec // the extension's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &doc) // Load has read it
	}

	if model == "" {
		was := settings.Routing.Fields()
		edit(&settings.Routing)

		err = put(doc, "routing", was, settings.Routing)
	} else {
		err = saveModel(doc, &settings, api.BaseModel(model), edit)
	}

	if err != nil {
		return Settings{}, err
	}

	data, err = json.MarshalIndent(doc, "", "  ")
	if err != nil {
		return Settings{}, fmt.Errorf("encode the OpenRouter settings: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(path), dirMode)
	if err != nil {
		return Settings{}, fmt.Errorf("make the settings directory: %w", err)
	}

	return settings, atomicfile.Write(path, append(data, '\n'), fileMode)
}

func saveModel(doc map[string]json.RawMessage, settings *Settings, model string, edit func(*Rule)) error {
	rules := map[string]json.RawMessage{}
	_ = json.Unmarshal(doc["models"], &rules) // Load has read it; without the key there are none

	rule := settings.Models[model]
	was := rule.Fields()
	edit(&rule)

	err := put(rules, model, was, rule)
	if err != nil {
		return err
	}

	if settings.Models == nil {
		settings.Models = map[string]Rule{}
	}

	settings.Models[model] = rule
	if rule.Empty() {
		delete(settings.Models, model)
	}

	doc["models"], err = json.Marshal(rules)
	if err != nil {
		return fmt.Errorf("encode the rules: %w", err)
	}

	return nil
}

// put writes rule under key in doc, where the rule had the fields was. Its other members, which are no field of a
// [Rule], stay, and a rule without any member goes.
func put(doc map[string]json.RawMessage, key string, was map[string]any, rule Rule) error {
	members := map[string]json.RawMessage{}
	_ = json.Unmarshal(doc[key], &members) // Load has read it; without the key it is a new rule

	for name := range was {
		maps.DeleteFunc(members, func(member string, _ json.RawMessage) bool { return strings.EqualFold(member, name) })
	}

	for name, value := range rule.Fields() {
		data, err := json.Marshal(value)
		if err != nil {
			return fmt.Errorf("encode the rule: %w", err)
		}

		members[name] = data
	}

	if len(members) == 0 {
		delete(doc, key)

		return nil
	}

	data, err := json.Marshal(members)
	if err != nil {
		return fmt.Errorf("encode the rule: %w", err)
	}

	doc[key] = data

	return nil
}

const (
	dirMode  = 0o700
	fileMode = 0o600
)
