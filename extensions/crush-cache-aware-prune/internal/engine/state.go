// Package engine implements cache-aware pruning independently of the SDK.
package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/value"
)

// ErrSubcommand reports an unsupported prune command.
var ErrSubcommand = errors.New("unknown /prune subcommand")

// State is one process's pruning state; a session change resets it.
type State struct {
	cfg    source
	ledger *ledger

	mu          sync.Mutex // guards every field below
	paused      bool       // /prune off
	invalidated bool       // the cached prefix is lost anyway; the next request applies pending prunes
	forced      bool       // /prune now
	ttl         time.Duration
	verdict     verdict
	pending     int // prunes waiting for the gate, and the tokens they would remove
	pendingToks int
	lastAt      time.Time // the last assistant message's timestamp
	prof        profile
	capping     bool // a context cap compaction runs
	compactions int  // compactions the cap started
	lastBytes   []byte
	pruned      []Pruned // the calls the last request carried as placeholders
}

// NewState returns a state with the defaults; call UseSettings to read the files.
func NewState() *State { return &State{ledger: newLedger()} }

// UseSettings reads the global file in agentDir and the project file in cwd, and again whenever one changes.
func (s *State) UseSettings(agentDir, cwd string) { s.cfg.use(settingsPaths(agentDir, cwd)) }

// SettingsFailure is why the settings files could not be read; nil when they could.
func (s *State) SettingsFailure() error { return s.cfg.failure() }

// CompressEnabled reports the compress.enabled setting.
func (s *State) CompressEnabled() bool { return s.cfg.get().Compress.Enabled }

// Restore resets the state and rebuilds the ledger from the session's entries (SDK entries as raw JSON), so a resumed
// session sends the same placeholders and its cached prefix still matches.
func (s *State) Restore(raws []json.RawMessage) {
	s.ledger.reset()

	s.mu.Lock()
	s.paused, s.forced, s.invalidated, s.ttl, s.lastAt = false, false, false, 0, time.Time{}
	s.pending, s.pendingToks, s.verdict, s.pruned = 0, 0, verdict{}, nil
	s.mu.Unlock()

	var saved []Entry

	var latest *Stats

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
				saved = append(saved, en)
			}
		case StatsType:
			var st Stats
			if json.Unmarshal(e.Data, &st) == nil {
				latest = &st
			}
		default:
		}
	}

	s.ledger.restore(saved, latest)
}

// Invalidate records that the cached prefix is lost anyway (a compaction, a model change), so pending prunes ride along
// on the next request.
func (s *State) Invalidate() {
	s.mu.Lock()
	s.invalidated = true
	s.mu.Unlock()
}

// Command applies a silent /prune subcommand: now, on or off.
func (s *State) Command(sub string) error {
	sub = strings.TrimSpace(sub)

	switch sub {
	case "now":
		s.mu.Lock()
		s.forced = true
		s.mu.Unlock()
	case "on", pruneOff:
		s.mu.Lock()
		s.paused = sub == pruneOff
		s.mu.Unlock()
	default:
		return fmt.Errorf("%w %q: use now, on or off", ErrSubcommand, sub)
	}

	return nil
}

// Request is one model request as PiG is about to send it. Current names the active model as PiG reports it; Model adds
// its prices.
type Request struct {
	Messages        []any
	Model           Model
	CurrentProvider string
	CurrentModel    string
}

// Result is what to do with a request: send Messages when it is not nil, and save Save when it is not nil.
type Result struct {
	Messages []any
	Save     *Entry
}

// Rewrite rewrites the messages of one request. Applied prunes are always re-applied, so the prefix the cache holds
// never changes back; new proposals are applied only when the gate allows it, otherwise they stay pending.
func (s *State) Rewrite(r Request) Result {
	if len(r.Messages) == 0 {
		return Result{}
	}

	cfg := s.cfg.get()
	conv := index(r.Messages)

	s.mu.Lock()
	deciding := cfg.Enabled && !s.paused
	ttl := s.ttl
	s.mu.Unlock()

	prof := resolve(r.Model, ttl)
	m := s.moment(r, conv)
	out := run(conv, cfg, s.ledger, prof, m, deciding)

	s.mu.Lock()
	s.prof = prof

	if deciding {
		s.verdict = out.Verdict
		s.pending, s.pendingToks = len(out.Fresh), out.FreshTokens

		if out.Verdict.Apply {
			s.pending, s.pendingToks = 0, 0
		}

		// An invalidation or /prune now covers this request only; a later request has a warm cache again.
		s.invalidated, s.forced = false, false
	}

	s.mu.Unlock()

	var res Result

	applied := deciding && out.Verdict.Apply && len(out.Fresh) > 0

	if applied {
		en := s.ledger.apply(out.Fresh, out.FreshKinds)
		res.Save = &en
	}

	s.ledger.request(out.Removed, applied, out.Verdict.Warm)

	pruned := prunedCalls(conv, s.ledger, out.Replace)

	s.mu.Lock()
	s.pruned = pruned
	s.mu.Unlock()

	if len(out.Replace) > 0 {
		res.Messages = replace(r.Messages, out.Replace)
	}

	return res
}

// MessageEnd learns the cache TTL in use from a finished message's usage.
func (s *State) MessageEnd(data map[string]any) {
	msg := object(data["message"])
	if msg["role"] != roleAssistant {
		return
	}

	usage := object(msg["usage"])
	write, _ := number(usage["cacheWrite"])
	write1h, has1h := number(usage["cacheWrite1h"])

	if ttl, ok := observedTTL(int(write), int(write1h), has1h); ok {
		s.mu.Lock()
		s.ttl = ttl
		s.mu.Unlock()
	}
}

func number(v any) (float64, bool) {
	switch n := v.(type) {
	case float64:
		return n, true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}

// StatsToSave are the cumulative statistics to store once per agent run; ok is false before any request.
func (s *State) StatsToSave() (stats Stats, ok bool) {
	st := s.ledger.snapshot()

	return st, st.Requests > 0
}

// moment reads the cache state from the conversation: the idle time since the last assistant message and whether the
// model changed since it.
func (s *State) moment(r Request, conv *conversation) moment {
	s.mu.Lock()
	m := moment{Invalidated: s.invalidated, Forced: s.forced}
	s.mu.Unlock()

	for _, raw := range slices.Backward(conv.Messages) {
		msg := object(raw)
		if msg["role"] != roleAssistant {
			continue
		}

		if ms, ok := number(msg["timestamp"]); ok && ms > 0 {
			at := time.UnixMilli(int64(ms))
			m.Since = time.Since(at)

			s.mu.Lock()
			s.lastAt = at
			s.mu.Unlock()
		}

		provider, name := value.As[string](msg["provider"]), value.As[string](msg["model"])

		if name != "" && (name != r.CurrentModel || (provider != "" && provider != r.CurrentProvider)) {
			m.Invalidated = true
		}

		break
	}

	return m
}
