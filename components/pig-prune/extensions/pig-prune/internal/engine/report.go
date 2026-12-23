package engine

import (
	"bytes"
	"errors"
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

const (
	thousand  = 1000
	percentOf = 100
)

// Short is a token count for the footer: 850, 12.3k.
func Short(tokens int) string {
	if tokens >= thousand {
		return fmt.Sprintf("%.1fk", float64(tokens)/thousand)
	}

	return strconv.Itoa(tokens)
}

// StatusText is the footer status, "" for nothing.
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
		text = strings.TrimSpace(text + " " + rowtext.GlyphSeparator + " pending " + Short(pendingToks))
	}

	if queued := s.queueCopy(); queued.Count() > 0 {
		text = strings.TrimSpace(text + " " + rowtext.GlyphSeparator + " compress queued " + strconv.Itoa(queued.Count()))
	}

	return text
}

// Figures are what the report publishes, flat.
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
	RebuildCost, NetSavings  int

	PendingResults, PendingTokens int
	QueuedCompress, QueuedTokens  int

	Apply, Warm bool
	Reason      string

	DecisionHorizon int
	DecisionRemoved int
	DecisionTail    int
	DecisionMargin  float64
	DecisionSaving  float64
	DecisionRebuild float64
	DecisionPaid    int

	CapEnabled, CapActive, Compacting bool
	MaxTokens, Window, Used           int
	Percent                           float64
	Compactions, PreExpiries          int

	CompressEnabled bool
	CompressResults int

	NudgeCount      int
	LastNudgeTokens int
	LastNudgeAt     int64

	SettingsErrors      []string
	SettingsUnknownKeys []string
}

// Figures collects the figures for model and the context usage.
func (s *State) Figures(model Model, window int, used *int, host CompactionSettings) Figures {
	cfg := s.cfg.get()
	st := s.ledger.snapshot()
	counts := s.ledger.counts()
	observedTTL := s.observedTTLFor(model)
	observed := observedTTL > 0

	s.mu.Lock()

	prof := s.prof
	if prof.Name == "" || (s.lastModel != (Model{}) && s.lastModel != model) {
		prof = resolve(model, observedTTL)
	}

	f := Figures{
		Enabled: cfg.Enabled, Paused: s.paused, Requests: st.Requests, PendingResults: s.pending,
		PendingTokens: s.pendingToks, Apply: s.verdict.Apply, Warm: s.verdict.Warm, Reason: s.verdict.Reason,
		Compacting: s.capping, Compactions: s.compactions, PreExpiries: s.preExpiries,
		DecisionHorizon: s.verdict.Horizon, DecisionRemoved: s.verdict.Removed, DecisionTail: s.verdict.Tail,
		DecisionMargin: s.verdict.Margin, DecisionSaving: s.verdict.Saving, DecisionRebuild: s.verdict.Rebuild,
		DecisionPaid: s.verdict.Paid,
	}
	invalidated, at := s.invalidated, s.lastAt
	now := s.now()
	f.QueuedCompress, f.QueuedTokens = s.queue.Count(), s.queue.Tokens
	f.NudgeCount = len(s.nudges)

	if len(s.nudges) > 0 {
		last := s.nudges[len(s.nudges)-1]
		f.LastNudgeTokens, f.LastNudgeAt = last.Tokens, last.At
	}

	s.mu.Unlock()

	f.ProfileName, f.Read, f.Write, f.TTL = prof.Name, prof.Read, prof.Write, prof.TTL
	f.TTLObserved, f.Known = observed, prof.Known
	f.CacheState, f.LastResponseAt = cacheState(prof, at, invalidated, now)
	f.Results, f.LastRequest, f.Tokens, f.ByKind = counts, s.ledger.lastRemoved(), st.total(), st.Saved
	f.FreeBatches, f.WarmBatches = st.FreeApplies, st.WarmApplies
	f.RebuildCost, f.NetSavings = st.RebuildCost, st.NetSavings
	f.CompressEnabled, f.CompressResults = cfg.Compress.Enabled, counts[kindCompress]
	f.CapEnabled, f.MaxTokens, f.Window = cfg.ContextCap.Enabled, cfg.CapLimit(window, host), window
	f.CapActive = f.MaxTokens > 0 && window > f.MaxTokens
	f.SettingsErrors = s.cfg.errors()
	f.SettingsUnknownKeys = s.cfg.unknownKeys()

	if used != nil {
		f.Used = *used
		if f.MaxTokens > 0 {
			f.Percent = float64(*used) * percentOf / float64(f.MaxTokens)
		}
	}

	return f
}

// cacheState is warm, cold, invalidated or unknown, and the time of the last response.
func cacheState(prof profile, at time.Time, invalidated bool, now time.Time) (state string, lastResponseAt int64) {
	switch {
	case invalidated:
		return "invalidated", at.UnixMilli()
	case at.IsZero():
		return "unknown", 0
	case prof.TTL > 0 && now.Sub(at) > prof.TTL+coldSlack:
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

// Pruned is one tool call whose result the last request carried as a placeholder: what the restore overlay lists.
type Pruned struct {
	ID     string
	Tool   string
	Target string // the file the call read or wrote, "" for other calls
	Kind   string
	Turn   int
	Tokens int
}

// ErrNotPruned reports a restore of a call that has no applied prune.
var ErrNotPruned = errors.New("not pruned")

// Pruned is the calls the last request carried as placeholders, oldest first.
func (s *State) Pruned() []Pruned {
	s.mu.Lock()
	defer s.mu.Unlock()

	return slices.Clone(s.pruned)
}

// Unprune restores a result for good. This rebuilds the cache.
func (s *State) Unprune(id string) (Entry, error) {
	e, ok := s.ledger.unprune(id)
	if !ok {
		return Entry{}, fmt.Errorf("restore %q: %w", id, ErrNotPruned)
	}

	s.mu.Lock()
	s.pruned = slices.DeleteFunc(s.pruned, func(p Pruned) bool { return p.ID == id })
	s.mu.Unlock()

	s.Invalidate()

	return e, nil
}

// prunedCalls are the calls of conv whose results plan replaced, in the order they were made.
func prunedCalls(conv *conversation, l *ledger, replaced map[int]string) []Pruned {
	var out []Pruned

	for _, x := range conv.Calls {
		_, kind, ok := l.get(x.ID)
		if !ok || x.Result < 0 {
			continue
		}

		if _, done := replaced[x.Result]; !done {
			continue
		}

		out = append(out, Pruned{ID: x.ID, Tool: x.Tool, Target: x.path(), Kind: kind, Turn: x.Turn, Tokens: x.Tokens})
	}

	return out
}

// StatusReport is the detailed status text for /prune status.
func (s *State) StatusReport(model Model, window int, used *int, host CompactionSettings) string {
	f := s.Figures(model, window, used, host)

	var b strings.Builder

	status := "on"
	if f.Paused {
		status = "paused"
	} else if !f.Enabled {
		status = "off"
	}

	fmt.Fprintf(&b, "Status: %s, %s so far\n", status, rowtext.Plural(f.Requests, "request"))

	label := model.ID
	if model.Provider != "" {
		label = model.Provider + "/" + model.ID
	}

	observed, known := "default", "unknown"
	if f.TTLObserved {
		observed = "observed"
	}

	if f.Known {
		known = "known"
	}

	fmt.Fprintf(&b, "Profile: %s (%s)\nPrices: read %.3g, write %.3g (%s)\nCache life: %s (%s)\n", label,
		f.ProfileName, f.Read, f.Write, known, ttlText(f.TTL), observed)
	fmt.Fprintf(&b, "Cache: %s\n", f.CacheState)

	decision := "wait"
	if f.Apply {
		decision = "prune"
	}

	if f.Reason != "" {
		decision += ", " + f.Reason
	}

	fmt.Fprintf(&b, "Last decision: %s\n", decision)
	fmt.Fprintf(&b, "Saving: %.1f over %s, against a rebuild of %.1f (margin %.2g)\n", f.DecisionSaving,
		rowtext.Plural(f.DecisionHorizon, "request"), f.DecisionRebuild, f.DecisionMargin)
	fmt.Fprintf(&b, "Tokens: %s removed, %s rebuilt after them, %s paid for\n", Short(f.DecisionRemoved),
		Short(f.DecisionTail), Short(f.DecisionPaid))
	fmt.Fprintf(&b, "Waiting: %s to compress, %s tokens\n",
		rowtext.Plural(f.QueuedCompress, "call"), Short(f.QueuedTokens))
	fmt.Fprintf(&b, "Last nudge: %s\n", nudgeSummary(f))

	settingsErrors := "none"
	if len(f.SettingsErrors) > 0 {
		settingsErrors = strings.Join(f.SettingsErrors, "; ")
	}

	fmt.Fprintf(&b, "Settings errors: %s\n", settingsErrors)

	return strings.TrimRight(b.String(), "\n")
}

func nudgeSummary(f Figures) string {
	if f.NudgeCount == 0 {
		return "none"
	}

	at := ""
	if f.LastNudgeAt > 0 {
		at = " at " + time.UnixMilli(f.LastNudgeAt).Format(time.RFC3339)
	}

	return fmt.Sprintf("%d so far, last at %s tokens%s", f.NudgeCount, Short(f.LastNudgeTokens), at)
}

// StatsReport is the cumulative statistics text for /prune stats.
func (s *State) StatsReport() string {
	st := s.ledger.snapshot()
	counts := s.ledger.counts()

	var b strings.Builder

	fmt.Fprintf(&b, "Requests: %d\n", st.Requests)
	fmt.Fprintf(&b, "Saved: %s token-requests\nRebuild cost: %d\nNet savings: %d\n",
		Short(st.total()), st.RebuildCost, st.NetSavings)
	fmt.Fprintf(&b, "Batches: %d while the cache was cold, %d while warm\n", st.FreeApplies, st.WarmApplies)

	kinds := []string{kindDuplicate, kindSuperseded, kindFailed, kindCompress, kindHand}
	for _, kind := range kinds {
		name := strings.ToUpper(kind[:1]) + kind[1:]
		fmt.Fprintf(&b, "%s: %s tokens, %d applied\n", name, Short(st.Saved[kind]), counts[kind])
	}

	return b.String()
}

// ttlText is a cache lifetime without the units that are zero: "1h", "5m".
func ttlText(d time.Duration) string {
	text := d.String()
	for _, unit := range []string{"m0s", "h0m"} {
		if strings.HasSuffix(text, unit) {
			text = text[:len(text)-len("0s")]
		}
	}

	return text
}
