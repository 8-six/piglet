package crush

import (
	"cmp"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

var (
	errNoModel      = errors.New("crush-model: no model given")
	errUnknownLevel = errors.New("crush-thinking: unknown level")
)

// modelsLife is how long the list of available models is reused before the registry is asked again.
const modelsLife = time.Minute

// thinkingLevels are PiG's levels from the lowest; PiG clamps a level the model does not take.
//
//nolint:gochecknoglobals // read-only table
var thinkingLevels = []string{"off", "minimal", "low", "medium", "high", "xhigh"}

// modelFile is the `models` object of the live file, read by frontend/models.List.
type modelFile struct {
	Current   string       `json:"current,omitempty"`
	Thinking  string       `json:"thinking,omitempty"`
	Levels    []string     `json:"levels,omitempty"`
	Available []modelEntry `json:"available,omitempty"`
	Pinned    []string     `json:"pinned,omitempty"`
}

type modelEntry struct {
	Provider  string `json:"provider"`
	ID        string `json:"id"`
	Name      string `json:"name,omitempty"`
	Reasoning bool   `json:"reasoning,omitempty"`
}

// entryOf reads a model object of PiG's registry; ok is false for one without a provider or an id.
func entryOf(model map[string]any) (entry modelEntry, ok bool) {
	entry = modelEntry{Provider: str(model["provider"]), ID: str(model["id"]), Name: str(model["name"])}
	reasoning, _ := model["reasoning"].(bool) //nolint:revive // anything but true is a model that does not reason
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

	for _, model := range available {
		if entry, ok := entryOf(model); ok {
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
	s.mu.Lock()
	stale := s.models == nil || time.Since(s.modelsAt) > modelsLife
	s.mu.Unlock()

	if stale {
		list := modelList(ctx)

		s.mu.Lock()
		s.models, s.modelsAt = list, time.Now()
		s.mu.Unlock()
	}

	s.mu.Lock()
	available := s.models
	s.mu.Unlock()

	file := &modelFile{Current: ctx.ModelQualified(), Available: available}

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

// modelCommand switches the model to the `provider/id` it is given. It opens nothing: the sidebar's overlay sends it.
func modelCommand(ctx sdk.Context, args string) error {
	spec := strings.TrimSpace(args)
	if spec == "" {
		return errNoModel
	}

	_, err := ctx.SetModelNamed(spec)
	if err != nil {
		ctx.Notify("pig-crush: "+err.Error(), "error")
	}

	return nil
}

// thinkingCommand sets the thinking level it is given, and opens nothing.
func thinkingCommand(ctx sdk.Context, args string) error {
	level := strings.TrimSpace(args)
	if !slices.Contains(thinkingLevels, level) {
		return fmt.Errorf("%w %q", errUnknownLevel, level)
	}

	ctx.SetThinkingLevel(level)

	return nil
}
