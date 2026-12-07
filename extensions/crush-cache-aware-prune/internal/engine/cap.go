package engine

// CapStart is a context cap compaction to run.
type CapStart struct {
	Tokens, Limit int
}

// BeginCap decides the context cap: when a run leaves tokens above the cap on a model whose window is larger and no cap
// compaction runs, it marks one as running and returns it. allowed is asked last, so PiG's settings are read only when
// everything else says compact. Call EndCap when the compaction ends.
func (s *State) BeginCap(tokens *int, window int, allowed func() bool) (CapStart, bool) {
	cfg := s.cfg.get()
	if !cfg.ContextCap.Enabled || tokens == nil {
		return CapStart{}, false
	}

	limit := cfg.ContextCap.MaxTokens
	if window <= limit || *tokens <= limit || !allowed() {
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

// EndCap marks the cap compaction as finished.
func (s *State) EndCap() {
	s.mu.Lock()
	s.capping = false
	s.mu.Unlock()
}

// CompactionAllowed reads PiG's settings: compaction must be on, and the model must have no compaction.modelOverrides
// entry (the user tuned those).
func CompactionAllowed(all map[string]any, provider, model string) bool {
	compaction := object(all["compaction"])
	if enabled, ok := compaction["enabled"].(bool); ok && !enabled {
		return false
	}

	_, tuned := object(compaction["modelOverrides"])[provider+"/"+model]

	return !tuned
}
