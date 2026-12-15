package subagent

import (
	"cmp"
	"crypto/rand"
	"fmt"
	"slices"
	"sync"
	"sync/atomic"
)

// Registry holds the runs of a session and maps child session IDs back to their run.
type Registry struct {
	// mu guards runs and children.
	mu   sync.Mutex
	runs map[string]*Run
	// children are the runs by their child session's ID.
	children map[string]*Run
	next     atomic.Int64
	prefix   string

	// HandoffDir is where child handoff files are written; they are removed with their run.
	HandoffDir string

	// OnChange is called after any run changes; the panel redraws from it.
	OnChange func()
}

// NewRegistry returns an empty registry.
func NewRegistry(handoffDir string) *Registry {
	return &Registry{
		runs: map[string]*Run{}, children: map[string]*Run{},
		HandoffDir: handoffDir, prefix: rand.Text(),
	}
}

// NewID returns a short unique run ID such as `explore-3`.
func (g *Registry) NewID(modeName string) string {
	return fmt.Sprintf("%s-%s-%d", sanitize(modeName), g.prefix, g.next.Add(1))
}

// sanitize is name lower-cased with anything but letters and digits as -; "agent" when empty.
func sanitize(name string) string {
	out := make([]rune, 0, len(name))

	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			out = append(out, r)
		case r >= 'A' && r <= 'Z':
			out = append(out, r+'a'-'A')
		default:
			out = append(out, '-')
		}
	}

	if len(out) == 0 {
		return "agent"
	}

	return string(out)
}

// DisposeAll ends every run; used at session shutdown.
func (g *Registry) DisposeAll() {
	for _, s := range g.Snapshots() {
		if r, ok := g.Get(s.ID); ok {
			_ = r.stop() // the run may have ended already
		}

		g.remove(s.ID)
	}
}

// Get returns a run by ID.
func (g *Registry) Get(id string) (*Run, bool) {
	g.mu.Lock()
	defer g.mu.Unlock()

	r, ok := g.runs[id]

	return r, ok
}

// Child returns the run whose child session has this ID, when that session's events reach this instance.
func (g *Registry) Child(sessionID string) (*Run, bool) {
	if sessionID == "" {
		return nil, false
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	r, ok := g.children[sessionID]

	return r, ok
}

// Snapshots returns every run, oldest first.
func (g *Registry) Snapshots() []Snapshot {
	g.mu.Lock()
	runs := make([]*Run, 0, len(g.runs))

	for _, r := range g.runs {
		runs = append(runs, r)
	}

	g.mu.Unlock()

	out := make([]Snapshot, len(runs))

	for i, r := range runs {
		out[i] = r.Snapshot()
	}

	slices.SortFunc(out, func(a, b Snapshot) int {
		if order := a.Started.Compare(b.Started); order != 0 {
			return order
		}

		return cmp.Compare(a.ID, b.ID)
	})

	return out
}

// add records r and announces the change.
func (g *Registry) add(r *Run) {
	g.mu.Lock()
	g.runs[r.ID] = r
	g.mu.Unlock()

	g.changed()
}

func (g *Registry) bindChild(sessionID string, r *Run) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.children[sessionID] = r
}

// prune disposes the oldest finished runs beyond keep.
func (g *Registry) prune(keep int) {
	snaps := g.Snapshots()

	finished := 0

	for _, snap := range slices.Backward(snaps) {
		if !snap.Status.Finished() {
			continue
		}

		finished++
		if finished > keep {
			run, ok := g.Get(snap.ID)
			if ok && run.needsDelivery() {
				continue
			}

			g.remove(snap.ID)
		}
	}
}

// remove forgets the run id and its child session.
func (g *Registry) remove(id string) {
	g.mu.Lock()
	r := g.runs[id]
	delete(g.runs, id)

	for sid, child := range g.children {
		if child == r {
			delete(g.children, sid)
		}
	}

	g.mu.Unlock()

	if r == nil {
		return
	}

	r.mu.Lock()
	session, sessionID := r.session, r.sessionID
	r.session = nil
	r.mu.Unlock()

	if session != nil {
		session.Dispose()
	}

	RemoveHandoff(g.HandoffDir, sessionID)
	g.changed()
}

// changed calls OnChange when set.
func (g *Registry) changed() {
	if g.OnChange != nil {
		g.OnChange()
	}
}
