package store

import (
	"errors"
	"slices"
	"time"
)

// Begin opens a new turn; files touched from now on belong to it. An empty turn is dropped when the next begins.
func (s *Store) Begin(label string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.current >= 0 && s.idx.Turns[s.current].empty() {
		s.idx.Turns = s.idx.Turns[:s.current]
	}

	s.open(label)
}

// open appends an empty turn and makes it the open one. The caller holds mu.
func (s *Store) open(label string) {
	s.idx.Turns = append(s.idx.Turns, Turn{ID: s.idx.Next, Label: label, Time: time.Now()})
	s.idx.Next++
	s.current = len(s.idx.Turns) - 1
}

// Before records path's content before the open turn changes it and returns the turn's id; the caller hands the id back
// to [Store.After], so a result that arrives after a newer turn began still lands in the turn that started the call.
// Later calls for the same path in the turn do nothing. A new change clears the redo stack. With no open turn it opens
// one.
//
// A path that cannot be kept (outside the workspace, too large, not a regular file) is recorded in the turn as skipped
// with its reason, shown in the report, and the error is returned too.
func (s *Store) Before(path string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.current < 0 {
		s.open(NoPrompt)
	}

	t := &s.idx.Turns[s.current]
	if slices.ContainsFunc(t.Files, func(f File) bool { return f.Path == path }) {
		return t.ID, nil
	}

	st, err := s.put(path)
	if err != nil {
		return t.ID, errors.Join(err, s.skip(t, path, err))
	}

	t.Files = append(t.Files, File{Path: path, Before: st.hash, After: st.hash, BeforeMode: st.mode, AfterMode: st.mode})
	s.idx.Redo = nil

	err = s.save()
	if err != nil {
		return t.ID, err
	}

	return t.ID, s.collect()
}

// After records what the agent left at path in the turn with id turn, for the conflict check on undo; turn 0 means the
// open turn. A turn that no longer exists or never kept the path is ignored. When the content cannot be read the file
// is marked incomplete, which stops any restore of the turn, and the error is returned.
func (s *Store) After(turn int, path string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	t := s.turn(turn)
	if t == nil {
		return nil
	}

	i := slices.IndexFunc(t.Files, func(f File) bool { return f.Path == path })
	if i < 0 {
		return nil
	}

	st, err := s.put(path)
	if err != nil {
		t.Files[i].Incomplete = true

		return errors.Join(err, s.save())
	}

	t.Files[i].Incomplete = false
	t.Files[i].After, t.Files[i].AfterMode = st.hash, st.mode

	return s.save()
}

// turn is the turn with id among those an undo can restore; id 0 is the open turn. The caller holds mu.
func (s *Store) turn(id int) *Turn {
	if id == 0 {
		if s.current < 0 {
			return nil
		}

		return &s.idx.Turns[s.current]
	}

	i := slices.IndexFunc(s.idx.Turns, func(t Turn) bool { return t.ID == id })
	if i < 0 {
		return nil
	}

	return &s.idx.Turns[i]
}

// skip records that path was not kept and saves. The caller holds mu.
func (s *Store) skip(t *Turn, path string, cause error) error {
	if slices.ContainsFunc(t.Skipped, func(k Skip) bool { return k.Path == path }) {
		return nil
	}

	t.Skipped = append(t.Skipped, Skip{Path: path, Reason: reason(cause)})

	return s.save()
}

// reason is cause in the words the report shows.
func reason(cause error) string {
	switch {
	case errors.Is(cause, ErrOutsideWorkspace):
		return "outside the workspace"
	case errors.Is(cause, ErrTooLarge):
		return "too large to keep"
	case errors.Is(cause, ErrUnsupportedFile):
		return "not a regular file"
	case errors.Is(cause, ErrChanged):
		return "changed while it was read"
	default:
		return cause.Error()
	}
}
