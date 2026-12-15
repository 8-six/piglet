// Package store keeps per-turn checkpoints of the files an agent changes: the content each file had before the turn
// first touched it, and the content the agent left. Undo puts the before contents back (deleting files the turn
// created), after checking that nobody changed a file since the agent did; redo reverses an undo.
//
// Contents are stored once each, by SHA-256, under the store's directory, with an index.json beside them, so a resumed
// session keeps its checkpoints. Every file operation in the workspace goes through an open root directory and refuses
// symlinks that leave it, and a restore is all or nothing: it stages every file first, replaces them one by one, and
// puts the earlier files back if a later one fails.
package store

import (
	"fmt"
	"os"
	"path/filepath"
	"sync"
)

// NoPrompt labels a turn that began without a prompt.
const NoPrompt = "(no prompt)"

// Store is the checkpoints of one session. Its methods are safe for concurrent use.
type Store struct {
	// dir holds index.json and the content blobs, named by hash.
	dir string
	ws  *workspace

	// mu guards idx and current.
	mu sync.Mutex
	// idx is the index, saved after each change.
	idx index
	// current is the index into idx.Turns of the open turn; -1 when none.
	current int

	// afterApply is a test seam: it runs once the files of a restore are replaced and before the index is saved.
	afterApply func()
}

// Open loads the store in dir for the workspace at root, creating it when missing. An index that names a path outside
// the workspace or a malformed hash is refused with [ErrIndexInvalid].
func Open(dir, root string) (*Store, error) {
	ws, err := openWorkspace(root)
	if err != nil {
		return nil, err
	}

	err = os.MkdirAll(filepath.Join(dir, blobDir), dirMode)
	if err != nil {
		_ = ws.rt.Close() // nothing to do if close fails after the data is written

		return nil, fmt.Errorf("create store %s: %w", dir, err)
	}

	idx, err := loadIndex(dir)
	if err == nil {
		err = idx.validate(ws)
	}

	if err != nil {
		_ = ws.rt.Close() // nothing to do if close fails after the data is written

		return nil, err
	}

	return &Store{dir: dir, ws: ws, idx: idx, current: -1}, nil
}

// Close releases the workspace directory the store holds open.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.ws.rt.Close()
}
