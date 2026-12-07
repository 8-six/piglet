package store

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// absent is the hash of a file that did not exist.
const absent = ""

// state is a file as it is on disk or as a restore will leave it.
type state struct {
	hash string
	mode fs.FileMode
}

// put keeps path's content in the blobs and returns its hash and mode; absent for a missing file.
func (s *Store) put(path string) (state, error) {
	snap, err := s.ws.read(path)
	if err != nil {
		return state{}, err
	}

	if !snap.exists {
		return state{hash: absent}, nil
	}

	h := hash(snap.data)

	_, err = os.Stat(s.blob(h))
	if err == nil {
		return state{hash: h, mode: snap.mode}, nil
	}

	err = writeDurable(filepath.Join(s.dir, blobDir), h, snap.data)
	if err != nil {
		return state{}, fmt.Errorf("keep %s: %w", path, err)
	}

	return state{hash: h, mode: snap.mode}, nil
}

// get returns the content with hash h, checking that it still matches the hash.
func (s *Store) get(h string) ([]byte, error) {
	data, err := os.ReadFile(s.blob(h))
	if err != nil {
		return nil, fmt.Errorf("%w: %s: %w", ErrCorrupt, h, err)
	}

	if hash(data) != h {
		return nil, fmt.Errorf("%w: %s does not match its hash", ErrCorrupt, h)
	}

	return data, nil
}

// blob is where the content with hash h is kept.
func (s *Store) blob(h string) string { return filepath.Join(s.dir, blobDir, h) }

// blobPath is where the content with hash h is kept, "" for absent content.
func (s *Store) blobPath(h string) string {
	if h == absent {
		return ""
	}

	return s.blob(h)
}

// size is the byte size of the kept content with hash h; 0 for absent or unreadable content.
func (s *Store) size(h string) int64 {
	if h == absent {
		return 0
	}

	info, err := os.Stat(s.blob(h))
	if err != nil {
		return 0
	}

	return info.Size()
}

// hash is data's SHA-256, hex.
func hash(data []byte) string {
	sum := sha256.Sum256(data)

	return hex.EncodeToString(sum[:])
}

// collect removes blobs no index entry names and leftover temporary files. The caller holds mu, and the index on disk
// has already been saved, so nothing it names is removed.
func (s *Store) collect() error {
	used := make(map[string]bool)

	for _, turns := range [][]Turn{s.idx.Turns, s.idx.Redo} {
		for _, turn := range turns {
			for _, file := range turn.Files {
				used[file.Before] = true
				used[file.After] = true
			}
		}
	}

	entries, err := os.ReadDir(filepath.Join(s.dir, blobDir))
	if err != nil {
		return fmt.Errorf("list blobs: %w", err)
	}

	for _, entry := range entries {
		if entry.IsDir() || used[entry.Name()] {
			continue
		}

		err = os.Remove(s.blob(entry.Name()))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove unused blob: %w", err)
		}
	}

	return nil
}
