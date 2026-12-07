package store

import (
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

var errBadHash = errors.New("bad blob hash")

const (
	indexFile = "index.json"
	hashBytes = 32
)

// index is the store's index.json: every turn, and what a redo can reapply.
type index struct {
	Next int `json:"next"`
	// Turns are the turns an undo can restore, oldest first.
	Turns []Turn `json:"turns"`
	// Redo are the turns undone since the last change, last undone last.
	Redo []Turn `json:"redo"`
}

// loadIndex reads dir's index.json; a missing file is an empty index.
func loadIndex(dir string) (index, error) {
	idx := index{Next: 1}
	path := filepath.Join(dir, indexFile)

	data, err := os.ReadFile(path) //nolint:gosec // the store's own index
	if errors.Is(err, fs.ErrNotExist) {
		return idx, nil
	}

	if err != nil {
		return index{}, fmt.Errorf("read %s: %w", path, err)
	}

	err = json.Unmarshal(data, &idx)
	if err != nil {
		return index{}, fmt.Errorf("decode %s: %w", path, err)
	}

	idx.Next = max(idx.Next, 1)

	return idx, nil
}

// validate checks every stored hash and path, so a tampered index cannot make a restore touch anything else.
func (idx index) validate(ws *workspace) error {
	for _, turns := range [][]Turn{idx.Turns, idx.Redo} {
		for _, turn := range turns {
			for _, file := range turn.Files {
				err := checkFile(ws, file)
				if err != nil {
					return fmt.Errorf("%w: turn %d: %w", ErrIndexInvalid, turn.ID, err)
				}
			}
		}
	}

	return nil
}

func checkFile(ws *workspace, file File) error {
	for _, h := range []string{file.Before, file.After} {
		if h != absent && !validHash(h) {
			return fmt.Errorf("%w %q", errBadHash, h)
		}
	}

	_, err := ws.rel(file.Path)

	return err
}

// validHash reports whether h is a lowercase hex SHA-256, which also keeps it from being a path.
func validHash(h string) bool {
	raw, err := hex.DecodeString(h)

	return err == nil && len(raw) == hashBytes && hex.EncodeToString(raw) == h
}

// clone copies the slices, so a failed change can put the index back.
func (idx index) clone() index {
	idx.Turns = slices.Clone(idx.Turns)
	idx.Redo = slices.Clone(idx.Redo)

	return idx
}

// save writes the index durably: a temporary file, fsync, rename. The caller holds mu.
func (s *Store) save() error {
	data, err := json.MarshalIndent(s.idx, "", "  ")
	if err != nil {
		return fmt.Errorf("encode the index: %w", err)
	}

	err = writeDurable(s.dir, indexFile, data)
	if err != nil {
		return fmt.Errorf("save the index: %w", err)
	}

	return nil
}
