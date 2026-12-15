package store

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"strings"
)

// direction is which way a restore goes: [undoing] puts the before contents back, [redoing] the after contents.
type direction int

const (
	undoing direction = iota
	redoing
)

// policy is whether a restore goes on over files that changed since the agent left them.
type policy int

const (
	checked policy = iota
	forced
)

func policyOf(force bool) policy { //nolint:revive // the public Undo, Redo and UndoTo take the user's "force" as a bool
	if force {
		return forced
	}

	return checked
}

// Conflict is a file changed since the agent left it.
type Conflict struct {
	// Path is the file's absolute path.
	Path string
}

// change is one file of a restore: what is on disk now, which is what a rollback puts back, and what the restore
// leaves.
type change struct {
	path, rel string
	current   state
	target    state
	// staged is the temporary file holding the target, relative to the workspace; empty when the target is absent.
	staged string
	// made are the directories staging created, outermost first.
	made    []string
	applied bool
}

// plan is a restore that has been checked and staged but not yet applied.
type plan struct {
	s       *Store
	changes []*change
	// inverse is the turn that reverses the restore, built from what is on disk now.
	inverse Turn
	// conflicts are the files whose content is not what the agent left.
	conflicts []Conflict
}

// plan checks turn t against what is on disk and lists the files that changed since the agent left them. It changes
// nothing; [plan.stage] does. The plan's inverse is built from what is on disk now, so a forced restore keeps the
// content it replaced. The caller holds mu.
func (s *Store) plan(t Turn, dir direction) (*plan, error) {
	inverse := t
	inverse.Files = slices.Clone(t.Files)

	p := &plan{s: s}

	for i, f := range t.Files {
		c, expected, err := s.examine(f, dir)
		if err != nil {
			return nil, err
		}

		if dir == undoing {
			inverse.Files[i].After, inverse.Files[i].AfterMode = c.current.hash, c.current.mode
		} else {
			inverse.Files[i].Before, inverse.Files[i].BeforeMode = c.current.hash, c.current.mode
		}

		if c.current.hash != expected {
			p.conflicts = append(p.conflicts, Conflict{Path: f.Path})
		}

		p.changes = append(p.changes, c)
	}

	p.inverse = inverse

	return p, nil
}

// examine reads what is on disk for f, checks that the content it will write is intact, and returns the change and the
// hash the file is expected to have.
func (s *Store) examine(f File, dir direction) (*change, string, error) {
	if f.Incomplete {
		return nil, "", fmt.Errorf("%w: %s", ErrIncomplete, f.Path)
	}

	rel, err := s.ws.rel(f.Path)
	if err != nil {
		return nil, "", err
	}

	current, err := s.put(f.Path)
	if err != nil {
		return nil, "", fmt.Errorf("read current %s: %w", f.Path, err)
	}

	target, expected := state{f.After, f.AfterMode}, f.Before
	if dir == undoing {
		target, expected = state{f.Before, f.BeforeMode}, f.After
	}

	if target.hash != absent {
		_, err = s.get(target.hash)
		if err != nil {
			return nil, "", fmt.Errorf("stage %s: %w", f.Path, err)
		}
	}

	return &change{path: f.Path, rel: rel, current: current, target: target}, expected, nil
}

// stage writes every target next to its file, creating missing directories; on an error it removes what it wrote.
func (p *plan) stage() error {
	for _, c := range p.changes {
		if c.target.hash == absent {
			continue
		}

		err := p.stageOne(c)
		if err != nil {
			p.discard()

			return fmt.Errorf("stage %s: %w", c.path, err)
		}
	}

	return nil
}

func (p *plan) stageOne(c *change) error {
	data, err := p.s.get(c.target.hash)
	if err != nil {
		return err
	}

	c.made, err = p.s.ws.ensureDir(filepath.Dir(c.rel))
	if err != nil {
		return err
	}

	c.staged, err = p.s.ws.stage(c.rel, data, c.target.mode)

	return err
}

// discard removes the staged files and the directories staging made.
func (p *plan) discard() {
	for _, c := range slices.Backward(p.changes) {
		if c.staged != "" {
			_ = p.s.ws.remove(c.staged) // best-effort cleanup; the file may already be gone
			c.staged = ""
		}

		p.s.ws.unmake(c.made)
		c.made = nil
	}
}

// apply puts every target in place, one rename (or removal) per file. If one fails it puts the files already changed
// back, and when that fails too the error is [ErrRollback] and names the files left changed.
func (p *plan) apply() error {
	for _, c := range p.changes {
		err := p.applyOne(c)
		if err != nil {
			err = fmt.Errorf("restore %s: %w", c.path, err)

			return errors.Join(err, p.rollback())
		}

		c.applied = true
	}

	return nil
}

// rollback puts back every applied file and then removes what staging left, including directories it made.
func (p *plan) rollback() error {
	err := p.revert()

	p.discard()

	return err
}

func (p *plan) applyOne(c *change) error {
	if c.target.hash == absent {
		return p.s.ws.remove(c.rel)
	}

	err := p.s.ws.install(c.staged, c.rel)
	if err == nil {
		c.staged = ""
	}

	return err
}

// revert puts the applied files back to what they were before the plan, newest first. A file it cannot put back is
// named in the returned [ErrRollback]; nil means every file is as it was.
func (p *plan) revert() error {
	var failed []string

	var causes []error

	for _, c := range slices.Backward(p.changes) {
		if !c.applied {
			continue
		}

		err := p.revertOne(c)
		if err != nil {
			failed = append(failed, c.path)
			causes = append(causes, err)

			continue
		}

		c.applied = false
	}

	if len(failed) == 0 {
		return nil
	}

	return errors.Join(fmt.Errorf("%w: %s", ErrRollback, strings.Join(failed, ", ")), errors.Join(causes...))
}

func (p *plan) revertOne(c *change) error {
	if c.current.hash == absent {
		return p.s.ws.remove(c.rel)
	}

	data, err := p.s.get(c.current.hash)
	if err != nil {
		return err
	}

	staged, err := p.s.ws.stage(c.rel, data, c.current.mode)
	if err != nil {
		return err
	}

	err = p.s.ws.install(staged, c.rel)
	if err != nil {
		_ = p.s.ws.remove(staged) // best-effort cleanup; the file may already be gone
	}

	return err
}
