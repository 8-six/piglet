package engine

import (
	"bytes"
	"fmt"
	"strconv"
	"strings"
	"time"
)

const (
	thousand  = 1000
	percentOf = 100
)

// StatusText is the footer status: what the last request pruned and what waits, "prune off" when paused, or "" for
// nothing to show.
func (s *State) StatusText() string {
	s.mu.Lock()
	pending, pendingToks, paused := s.pending, s.pendingToks, s.paused
	s.mu.Unlock()

	if paused {
		return "prune off"
	}

	text := ""
	if saved := s.ledger.lastRemoved(); saved > 0 {
		text = "pruned " + Short(saved)
	}

	if pending > 0 {
		text = strings.TrimSpace(text + " " + glyphSeparator + " pending " + Short(pendingToks))
	}

	return text
}

// Short is a token count for the footer: 850, 12.3k.
func Short(tokens int) string {
	if tokens >= thousand {
		return fmt.Sprintf("%.1fk", float64(tokens)/thousand)
	}

	return strconv.Itoa(tokens)
}

// Figures are what the report publishes, flat. window and used come from PiG's context usage; used is nil when it has
// no count.
type Figures struct {
	Enabled, Paused bool
	Requests        int

	ProfileName        string
	Read, Write        float64
	TTL                time.Duration
	TTLObserved, Known bool

	CacheState     string // warm, cold, invalidated or unknown
	LastResponseAt int64  // Unix milliseconds

	Results                  map[string]int // applied prunes by kind
	LastRequest, Tokens      int
	ByKind                   map[string]int
	FreeBatches, WarmBatches int

	PendingResults, PendingTokens int

	Apply, Warm bool
	Reason      string

	CapEnabled, CapActive, Compacting bool
	MaxTokens, Window, Used           int
	Percent                           float64
	Compactions                       int

	CompressEnabled bool
	CompressResults int
}

// Figures collects the figures.
func (s *State) Figures(window int, used *int) Figures {
	cfg := s.cfg.get()
	st := s.ledger.snapshot()
	counts := s.ledger.counts()

	s.mu.Lock()
	f := Figures{
		Enabled: cfg.Enabled, Paused: s.paused, Requests: st.Requests,
		PendingResults: s.pending, PendingTokens: s.pendingToks,
		Apply: s.verdict.Apply, Warm: s.verdict.Warm, Reason: s.verdict.Reason,
		Compacting: s.capping, Compactions: s.compactions,
	}
	prof, observed, invalidated, at := s.prof, s.ttl > 0, s.invalidated, s.lastAt
	s.mu.Unlock()

	f.ProfileName, f.Read, f.Write, f.TTL = prof.Name, prof.Read, prof.Write, prof.TTL
	f.TTLObserved, f.Known = observed, prof.Known
	f.CacheState, f.LastResponseAt = cacheState(prof, at, invalidated)
	f.Results, f.LastRequest, f.Tokens, f.ByKind = counts, s.ledger.lastRemoved(), st.total(), st.Saved
	f.FreeBatches, f.WarmBatches = st.FreeApplies, st.WarmApplies
	f.CompressEnabled, f.CompressResults = cfg.Compress.Enabled, counts[kindCompress]
	f.CapEnabled, f.MaxTokens, f.Window = cfg.ContextCap.Enabled, cfg.ContextCap.MaxTokens, window
	f.CapActive = window > cfg.ContextCap.MaxTokens

	if used != nil {
		f.Used = *used
		f.Percent = float64(*used) * percentOf / float64(cfg.ContextCap.MaxTokens)
	}

	return f
}

// cacheState says whether the cache is warm, cold, invalidated anyway, or unknown before any response, and when the
// last response came (Unix milliseconds).
func cacheState(prof profile, at time.Time, invalidated bool) (state string, lastResponseAt int64) {
	switch {
	case invalidated:
		return "invalidated", at.UnixMilli()
	case at.IsZero():
		return "unknown", 0
	case time.Since(at) > prof.TTL+coldSlack:
		return "cold", at.UnixMilli()
	default:
		return "warm", at.UnixMilli()
	}
}

// Changed reports whether body differs from the last one it was given.
func (s *State) Changed(body []byte) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	same := bytes.Equal(body, s.lastBytes)
	s.lastBytes = body

	return !same
}

// Forget makes the next Changed report a change, so the report is published again when asked for.
func (s *State) Forget() {
	s.mu.Lock()
	s.lastBytes = nil
	s.mu.Unlock()
}
