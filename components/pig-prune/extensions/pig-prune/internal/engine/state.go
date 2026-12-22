package engine

import (
	"encoding/json"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/8-six/truffle/extensions/pig-kit/value"
)

// State is one process's pruning state; a session change resets it.
type State struct {
	cfg    source
	ledger *ledger

	clockMu sync.RWMutex
	clock   func() time.Time

	mu          sync.Mutex // guards every field below
	paused      bool       // /prune off
	invalidated bool       // the cached prefix is lost anyway; the next request applies pending prunes
	forced      bool       // /prune now
	ttls        map[string]time.Duration
	verdict     verdict
	pending     int // prunes waiting for the gate, and the tokens they would remove
	pendingToks int
	lastAt      time.Time // the last assistant message's timestamp
	prof        profile
	lastModel   Model
	capping     bool // a context cap or pre-expiry compaction runs
	compactions int  // cap compactions started
	preExpiries int  // pre-expiry compactions started
	lastBytes   []byte
	pruned      []Pruned // the calls the last request carried as placeholders

	snapshot    *snapshot
	queue       Queued
	nudges      []Nudge
	lastTotal   int
	growthSum   int
	growthCount int
	preExpiry   preExpiryState
	prevPrompt  int                // prompt tokens of the last assistant response or cache_warm usage entry
	warmPending bool               // a warm apply waits for its response's real cache miss cost
	window      int                // the active model's context window from the last request
	host        CompactionSettings // PiG's compaction settings parsed for the active model; Enabled false fails closed
}

// NewState returns a state with the defaults; call UseSettings to read the files.
func NewState() *State {
	return &State{ledger: newLedger(), ttls: map[string]time.Duration{}, clock: time.Now}
}

// SetClock replaces the state's clock, so tests can drive TTLs, pre-expiry and nudges without sleeping.
func (s *State) SetClock(now func() time.Time) {
	s.clockMu.Lock()
	defer s.clockMu.Unlock()

	if now == nil {
		now = time.Now
	}

	s.clock = now
}

// UseSettings reads the global file in agentDir and the project file in cwd, and again whenever one changes.
func (s *State) UseSettings(agentDir, cwd string) { s.cfg.use(settingsPaths(agentDir, cwd)) }

// SettingsFailure is why the settings files could not be read; nil when they could.
func (s *State) SettingsFailure() error { return s.cfg.failure() }

// SettingsErrors lists the per-field validation errors and unknown keys from the last settings read.
func (s *State) SettingsErrors() []string { return s.cfg.errors() }

// SettingsUnknownKeys lists the unknown keys found in the pruning settings files.
func (s *State) SettingsUnknownKeys() []string { return s.cfg.unknownKeys() }

// ReloadSettings rereads the pruning settings files, returning their validation errors.
func (s *State) ReloadSettings() error { return s.cfg.reload() }

// SetSetting writes one dotted settings key in the settings file and reloads it.
func (s *State) SetSetting(key, val string) error { return s.cfg.Set(key, val) }

// CompressEnabled reports the compress.enabled setting.
func (s *State) CompressEnabled() bool { return s.cfg.get().Compress.Enabled }

// RecallEnabled reports the recall.enabled setting.
func (s *State) RecallEnabled() bool { return s.cfg.get().Recall.Enabled }

// ProtectedToolNames returns the built-in and settings-added protected tool names.
func (s *State) ProtectedToolNames() []string { return s.cfg.get().ProtectedToolNames() }

// SelectModel re-keys the active model to the model a model_select handler sees and re-resolves its cached profile
// from that provider/modelId's observed TTL, so the previous model's TTL is not carried to the new one.
func (s *State) SelectModel(model Model) {
	if model.Provider == "" && model.ID == "" {
		return
	}

	s.mu.Lock()
	s.lastModel = model
	s.prof = resolve(model, s.ttls[modelKey(model.Provider, model.ID)])
	s.mu.Unlock()
}

func modelKey(provider, id string) string {
	return strings.ToLower(provider + "\x00" + id)
}

// Restore resets the state and rebuilds the ledger, queue and nudges from the session's entries (SDK entries as raw
// JSON), so a resumed session sends the same placeholders and its cached prefix still matches.
func (s *State) Restore(raws []json.RawMessage) {
	s.ledger.reset()

	s.mu.Lock()
	s.paused, s.forced, s.invalidated = false, false, false
	s.ttls, s.lastAt, s.lastBytes = map[string]time.Duration{}, time.Time{}, nil
	s.pending, s.pendingToks, s.verdict, s.pruned, s.prof = 0, 0, verdict{}, nil, profile{}
	s.lastModel, s.snapshot, s.queue, s.nudges = Model{}, nil, Queued{}, nil
	s.lastTotal, s.growthSum, s.growthCount = 0, 0, 0
	s.capping, s.compactions, s.preExpiries = false, 0, 0
	s.preExpiry = preExpiryState{}
	s.warmPending, s.window = false, 0
	s.host = CompactionSettings{}
	s.mu.Unlock()

	log, usage := collectRestore(raws)
	s.ledger.restore(log.entries, log.stats)

	s.mu.Lock()
	if log.queue != nil {
		s.queue = log.queue.clone()
	}

	s.nudges = slices.Clone(log.nudges)
	s.lastAt, s.prevPrompt = usage.lastAt, usage.prevPrompt
	s.ttls = usage.ttls
	s.mu.Unlock()
}

// Invalidate records that the cached prefix is lost anyway (a compaction, a model change, a restore or a hand prune),
// so pending prunes ride along on the next request.
func (s *State) Invalidate() {
	s.mu.Lock()
	s.invalidated = true
	s.mu.Unlock()
}

// MessageEnd learns the cache TTL in use for the response's provider and model from its usage, and records the
// response time for cache ageing.
func (s *State) MessageEnd(data map[string]any) {
	msg := object(data["message"])
	if value.As[string](msg["role"]) != roleAssistant {
		return
	}

	at := s.now()
	if ms, ok := number(msg["timestamp"]); ok && ms > 0 {
		at = time.UnixMilli(int64(ms))
	}

	provider := value.As[string](msg["provider"])
	modelID := value.As[string](msg["model"])

	s.mu.Lock()
	if provider == "" {
		provider = s.lastModel.Provider
	}

	if modelID == "" {
		modelID = s.lastModel.ID
	}

	s.lastAt = at
	s.mu.Unlock()

	usage := object(msg["usage"])
	tokens := parseUsage(usage)

	if observed, ok := tokens.observedTTL(); ok && modelID != "" {
		s.mu.Lock()
		s.ttls[modelKey(provider, modelID)] = observed
		s.mu.Unlock()
	}

	s.recordUsage(tokens)
}

// restoredLog are the entries, latest stats, latest queue and all nudges found in a session log.
type restoredLog struct {
	entries []Entry
	stats   *Stats
	queue   *Queued
	nudges  []Nudge
}

// collectRestore reads the saved prune, stats, queue and nudge entries from the session log and scans the same
// entries for real usage, TTL refreshes and the last response time; the latest queue wins.
//
//nolint:gocognit,cyclop // one pass over the saved entries and their usage
func collectRestore(raws []json.RawMessage) (restoredLog, usageSnapshot) {
	var log restoredLog

	usage := scanUsage(raws)

	for _, raw := range raws {
		var e struct {
			Type       string          `json:"type"`
			CustomType string          `json:"customType"`
			Data       json.RawMessage `json:"data"`
		}
		if json.Unmarshal(raw, &e) != nil || e.Type != "custom" {
			continue
		}

		switch e.CustomType {
		case EntryType:
			var en Entry
			if json.Unmarshal(e.Data, &en) == nil {
				log.entries = append(log.entries, en)
			}
		case StatsType:
			var st Stats
			if json.Unmarshal(e.Data, &st) == nil {
				log.stats = &st
			}
		case QueueType:
			var q Queued
			if json.Unmarshal(e.Data, &q) == nil {
				log.queue = &q
			}
		case NudgeType:
			var n Nudge
			if json.Unmarshal(e.Data, &n) == nil {
				log.nudges = append(log.nudges, n)
			}
		default:
		}
	}

	return log, usage
}

// StatsToSave are the cumulative statistics to store once per agent run; ok is false before any request.
func (s *State) StatsToSave() (stats Stats, ok bool) {
	st := s.ledger.snapshot()

	return st, st.Requests > 0
}

func (s *State) now() time.Time {
	s.clockMu.RLock()
	now := s.clock
	s.clockMu.RUnlock()

	if now == nil {
		return time.Now()
	}

	return now()
}

func (s *State) observedTTLFor(model Model) time.Duration {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.ttls[modelKey(model.Provider, model.ID)]
}
