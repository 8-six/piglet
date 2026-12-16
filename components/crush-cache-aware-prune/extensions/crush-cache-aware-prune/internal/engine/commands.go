package engine

import (
	"errors"
	"fmt"
	"strings"
)

const pruneOff = "off"

// Completion describes an argument offered for /prune.
type Completion struct {
	Value       string
	Description string
}

// Completions returns the subcommands matching the unfinished argument.
func Completions(prefix string) []Completion {
	if strings.ContainsAny(prefix, " \t\n\r") {
		return nil
	}

	options := []Completion{
		{Value: "now", Description: "Prune on the next request"},
		{Value: "on", Description: "Enable pruning"},
		{Value: pruneOff, Description: "Pause pruning"},
		{Value: "reload", Description: "Read the settings files again"},
		{Value: "set", Description: "Set a setting: <key> <value>"},
		{Value: "restore", Description: "Restore a pruned result: <call id>"},
		{Value: "hand", Description: "Prune one result by hand: <call id>"},
		{Value: "status", Description: "Show pruning, cache and settings status"},
		{Value: "stats", Description: "Show cumulative pruning statistics"},
	}

	prefix = strings.ToLower(prefix)

	var out []Completion

	for _, option := range options {
		if option.Value != prefix && strings.HasPrefix(option.Value, prefix) {
			out = append(out, option)
		}
	}

	return out
}

// ErrSubcommand reports an unsupported prune command.
var ErrSubcommand = errors.New("unknown /prune subcommand")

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

// Errors a hand prune can fail with.
var (
	ErrUnknownCall   = errors.New("unknown tool call")
	ErrProtectedCall = errors.New("protected tool call")
	ErrRestoredCall  = errors.New("restored tool call")
	ErrAlreadyPruned = errors.New("tool call already pruned")
)

// HandTarget is what a hand prune would remove and whether the cache is currently warm.
type HandTarget struct {
	ID, Tool, Target string
	Turn, Tokens     int
	Warm             bool
}

// HandTarget resolves one call ID for a hand prune, rejecting unknown, protected, restored and already pruned calls.
func (s *State) HandTarget(id string) (HandTarget, error) {
	cfg := s.cfg.get()
	snap := s.snapshotCopy()

	var info callInfo

	found := false
	if snap != nil {
		info, found = snap.ByID[id]
	}

	if !found || info.Result < 0 {
		return HandTarget{}, fmt.Errorf("%w %q", ErrUnknownCall, id)
	}

	if cfg.protectedTools()[info.Tool] || protectedPath(info.Target, cfg.Protect.Paths) {
		return HandTarget{}, fmt.Errorf("%w %q (%s)", ErrProtectedCall, id, info.Tool)
	}

	if s.ledger.isRestored(id) {
		return HandTarget{}, fmt.Errorf("%w %q", ErrRestoredCall, id)
	}

	if _, _, done := s.ledger.get(id); done {
		return HandTarget{}, fmt.Errorf("%w %q", ErrAlreadyPruned, id)
	}

	return HandTarget{
		ID: id, Tool: info.Tool, Target: info.Target, Turn: info.Turn, Tokens: info.Tokens, Warm: s.cacheWarm(),
	}, nil
}

// HandPrune replaces one call's result by a hand-prune placeholder, invalidates the cache, and records the batch.
func (s *State) HandPrune(id string) (Entry, error) {
	target, err := s.HandTarget(id)
	if err != nil {
		return Entry{}, err
	}

	text := placeholder(reasonHand)
	entry := s.ledger.apply(map[string]string{id: text}, map[string]string{id: kindHand})

	if target.Warm {
		s.markWarmApply()
	} else {
		s.ledger.noteFreeApply()
	}

	s.Invalidate()

	return entry, nil
}

func (s *State) cacheWarm() bool {
	s.mu.Lock()
	prof, at, invalidated := s.prof, s.lastAt, s.invalidated
	s.mu.Unlock()

	if prof.Name == "" || at.IsZero() {
		return false
	}

	state, _ := cacheState(prof, at, invalidated, s.now())

	return state == "warm"
}
