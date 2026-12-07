package engine

import (
	"errors"
	"fmt"
	"slices"
)

// Pruned is one tool call whose result the last request carried as a placeholder: what the restore overlay lists.
// Tokens is the size of the full result, Turn the user turn of the call, from 1.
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

// Unprune restores the full result of call id from the next request on and keeps it from being pruned again. It returns
// the entry to save, so a resumed session restores it too. The cached prefix from that result on is rebuilt.
func (s *State) Unprune(id string) (Entry, error) {
	e, ok := s.ledger.unprune(id)
	if !ok {
		return Entry{}, fmt.Errorf("restore %q: %w", id, ErrNotPruned)
	}

	s.mu.Lock()
	s.pruned = slices.DeleteFunc(s.pruned, func(p Pruned) bool { return p.ID == id })
	s.mu.Unlock()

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
