package store

import (
	"errors"
	"fmt"
	"slices"
)

// Undo restores the files of the newest turn with changes. Without force, it changes nothing when a file's current
// content is not what the agent left, and returns [ErrConflict] with those files. The undone turn, holding the content
// it replaced, goes on the redo stack.
//
// The restore is all or nothing: every file is staged before the first one is replaced, and the files already replaced
// are put back if a later one fails. If the index cannot be saved afterwards the files are put back too and the error
// wraps [ErrIndexNotSaved]. When putting files back fails the error wraps [ErrRollback] and names the files left
// changed.
func (s *Store) Undo(force bool) (Turn, []Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.undoNewest(force)
}

// UndoTo undoes the newest turns, newest first, until the turn with id is undone too (or, for a turn that kept nothing,
// until none newer is left), and returns the turns it undid. A conflict stops it: the turns undone before stay undone,
// and are returned with the conflicts and the error, so a forced call can finish.
func (s *Store) UndoTo(id int, force bool) ([]Turn, []Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if !slices.ContainsFunc(s.idx.Turns, func(t Turn) bool { return t.ID == id && !t.empty() }) {
		return nil, nil, fmt.Errorf("%w: #%d", ErrUnknownTurn, id)
	}

	var done []Turn

	for {
		i := s.newest()
		if i < 0 || s.idx.Turns[i].ID < id {
			return done, nil, nil
		}

		t, conflicts, err := s.undoNewest(force)
		if err != nil {
			return done, conflicts, err
		}

		done = append(done, t)
	}
}

// Redo reapplies the newest undo, with the same conflict check and the same all-or-nothing restore as [Store.Undo].
func (s *Store) Redo(force bool) (Turn, []Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if len(s.idx.Redo) == 0 {
		return Turn{}, nil, ErrNothingToRedo
	}

	t := s.idx.Redo[len(s.idx.Redo)-1]

	conflicts, err := s.swap(t, redoing, policyOf(force), func(back Turn) {
		s.idx.Redo = s.idx.Redo[:len(s.idx.Redo)-1]
		s.idx.Turns = append(s.idx.Turns, back)
	})

	return t, conflicts, err
}

// undoNewest is Undo with mu held.
func (s *Store) undoNewest(force bool) (Turn, []Conflict, error) {
	i := s.newest()
	if i < 0 {
		return Turn{}, nil, ErrNothingToUndo
	}

	t := s.idx.Turns[i]

	conflicts, err := s.swap(t, undoing, policyOf(force), func(redo Turn) {
		s.idx.Turns = slices.Delete(s.idx.Turns, i, i+1)
		s.idx.Redo = append(s.idx.Redo, redo)
	})

	return t, conflicts, err
}

// newest is the index of the newest turn that kept files; -1 when none. The caller holds mu.
func (s *Store) newest() int {
	for i, t := range slices.Backward(s.idx.Turns) {
		if len(t.Files) > 0 {
			return i
		}
	}

	return -1
}

// swap restores turn t and, when that worked, moves it between the stacks with move and saves the index. If the save
// fails the files and the index are put back. The caller holds mu.
func (s *Store) swap(t Turn, dir direction, pol policy, move func(inverse Turn)) ([]Conflict, error) {
	p, err := s.plan(t, dir)
	if err != nil {
		return nil, err
	}

	if len(p.conflicts) > 0 && pol == checked {
		return p.conflicts, ErrConflict
	}

	err = p.stage()
	if err != nil {
		return nil, err
	}

	err = p.apply()
	if err != nil {
		return nil, err
	}

	if s.afterApply != nil {
		s.afterApply()
	}

	saved, current := s.idx.clone(), s.current

	move(p.inverse)

	s.current = -1

	err = s.save()
	if err == nil {
		return nil, nil
	}

	s.idx, s.current = saved, current

	revertErr := p.rollback()
	if revertErr != nil {
		return nil, errors.Join(err, revertErr)
	}

	return nil, fmt.Errorf("%w: %w", ErrIndexNotSaved, err)
}
