// Package engine implements crush-cache-aware-prune's cache-aware pruning, pricing, gate, context cap, compression,
// nudges, pre-expiry compaction, settings and reporting.
package engine

import (
	"math"
)

const (
	// defaultReserveTokens is PiG's compaction.reserveTokens default when the setting is absent.
	defaultReserveTokens = 16_384
	maxSafeInteger       = 1<<53 - 1
)

// CompactionSettings is PiG's effective compaction configuration for one model. ReserveTokens is the space PiG keeps
// free before it compacts; Enabled is false when the user disabled PiG compaction.
type CompactionSettings struct {
	Enabled       bool
	ReserveTokens int
}

// PiGCompaction parses PiG's effective settings map for provider/model. It returns ok false on a settings read
// failure, malformed compaction settings, or PiG compaction disabled, so callers fail closed instead of compacting
// behind the user's back. An exact provider/model modelOverrides entry supplies the reserve when it sets one.
func PiGCompaction(all map[string]any, readErr error, provider, model string) (CompactionSettings, bool) {
	if readErr != nil {
		return CompactionSettings{}, false
	}

	compaction, ok := compactionMap(all)
	if !ok {
		return CompactionSettings{}, false
	}

	enabled, ok := compactionEnabled(compaction)
	if !ok || !enabled {
		return CompactionSettings{Enabled: false}, false
	}

	reserve, ok := compactionReserve(compaction)
	if !ok {
		return CompactionSettings{}, false
	}

	override, ok := modelReserve(compaction, provider, model)
	if !ok {
		return CompactionSettings{}, false
	}

	if override != nil {
		reserve = *override
	}

	return CompactionSettings{Enabled: true, ReserveTokens: reserve}, true
}

func compactionMap(all map[string]any) (map[string]any, bool) {
	raw, exists := all["compaction"]
	if !exists || raw == nil {
		return map[string]any{}, true
	}

	compaction, ok := raw.(map[string]any)

	return compaction, ok
}

func compactionEnabled(compaction map[string]any) (enabled, valid bool) {
	raw, exists := compaction["enabled"]
	if !exists {
		return true, true
	}

	enabled, valid = raw.(bool)

	return enabled, valid
}

func compactionReserve(compaction map[string]any) (int, bool) {
	raw, exists := compaction["reserveTokens"]
	if !exists {
		return defaultReserveTokens, true
	}

	return safeNonNegativeInt(raw)
}

func modelReserve(compaction map[string]any, provider, model string) (*int, bool) {
	raw, exists := compaction["modelOverrides"]
	if !exists {
		return nil, true
	}

	overrides, ok := raw.(map[string]any)
	if !ok {
		return nil, false
	}

	key := provider + "/" + model
	if provider == "" && model == "" {
		return nil, true
	}

	entryRaw, found := overrides[key]
	if !found {
		return nil, true
	}

	entry, ok := entryRaw.(map[string]any)
	if !ok {
		return nil, false
	}

	rawReserve, set := entry["reserveTokens"]
	if !set {
		return nil, true
	}

	value, ok := safeNonNegativeInt(rawReserve)
	if !ok {
		return nil, false
	}

	return &value, true
}

// safeNonNegativeInt validates a JSON number as PiG's compaction token setting does: a safe, non-negative integer.
func safeNonNegativeInt(raw any) (int, bool) {
	var value float64

	switch v := raw.(type) {
	case float64:
		value = v
	case int:
		value = float64(v)
	case int64:
		value = float64(v)
	default:
		return 0, false
	}

	if math.IsNaN(value) || math.IsInf(value, 0) || math.Trunc(value) != value || value < 0 || value > maxSafeInteger {
		return 0, false
	}

	return int(value), true
}

// CapStart is a context cap compaction to run.
type CapStart struct {
	Tokens, Limit int
}

// CapLimit is the context cap from the current settings for window and PiG's compaction settings: an explicit
// contextCap.maxTokens wins, otherwise the model's context window minus PiG's compaction reserveTokens, matching
// PiG's compaction threshold contextTokens > contextWindow - reserveTokens. host.Enabled false means PiG compaction
// settings were unavailable, disabled or malformed, so the derived cap is zero.
func (s Settings) CapLimit(window int, host CompactionSettings) int {
	if s.ContextCap.MaxTokens > 0 {
		return s.ContextCap.MaxTokens
	}

	if !host.Enabled {
		return 0
	}

	return max(window-host.ReserveTokens, 0)
}

// host reports PiG's compaction settings through a live read; false means stop and fail closed.
type hostSettings func() (CompactionSettings, bool)

// BeginCap decides the context cap: when a run leaves tokens above the cap on a model whose context window is larger
// and no cap compaction runs, it marks one as running and returns it. host reads PiG's compaction settings; a read
// failure or disabled compaction skips compaction.
func (s *State) BeginCap(tokens *int, window int, host hostSettings) (CapStart, bool) {
	cfg := s.cfg.get()
	if !cfg.ContextCap.Enabled || tokens == nil {
		return CapStart{}, false
	}

	hostCfg, ok := host()
	if !ok {
		return CapStart{}, false
	}

	limit := cfg.CapLimit(window, hostCfg)
	if limit <= 0 || window <= limit || *tokens <= limit {
		return CapStart{}, false
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.capping {
		return CapStart{}, false
	}

	s.capping = true
	s.compactions++

	return CapStart{Tokens: *tokens, Limit: limit}, true
}

// EndCap marks the cap or pre-expiry compaction as finished.
func (s *State) EndCap() {
	s.mu.Lock()
	s.capping = false
	s.mu.Unlock()
}
