package store

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
)

const (
	// defaultMode is the mode of a file the restore creates when none was recorded.
	defaultMode = 0o644
	// defaultDirMode is the mode of a directory the restore creates.
	defaultDirMode = 0o755

	tempBytes = 8
)

// stage writes data to a new temporary file next to rel, with the given mode, and returns its name relative to the
// root. The data is fsynced, so a later rename puts a whole file in place.
func (w *workspace) stage(rel string, data []byte, mode fs.FileMode) (string, error) {
	if mode.Perm() == 0 {
		mode = defaultMode
	}

	var suffix [tempBytes]byte

	_, err := rand.Read(suffix[:])
	if err != nil {
		return "", fmt.Errorf("name a temporary file: %w", err)
	}

	name := filepath.Join(filepath.Dir(rel), ".checkpoint-"+hex.EncodeToString(suffix[:]))

	f, err := w.rt.OpenFile(name, os.O_WRONLY|os.O_CREATE|os.O_EXCL, fileMode)
	if err != nil {
		return "", w.fail(rel, "stage", err)
	}

	err = writeSynced(f, data, mode.Perm())
	if err != nil {
		_ = w.rt.Remove(name) // best-effort cleanup; the file may already be gone

		return "", fmt.Errorf("stage %s: %w", rel, err)
	}

	return name, nil
}

// install renames the staged file over rel and syncs the directory.
func (w *workspace) install(staged, rel string) error {
	err := w.rt.Rename(staged, rel)
	if err != nil {
		return w.fail(rel, "replace", err)
	}

	w.syncDir(filepath.Dir(rel))

	return nil
}

// ensureDir creates the missing directories above a file and returns those it made, outermost first, so a failed
// restore can remove them again.
func (w *workspace) ensureDir(dir string) ([]string, error) {
	var missing []string

	for d := dir; d != "."; d = filepath.Dir(d) {
		info, err := w.rt.Lstat(d)
		if err == nil {
			if !info.IsDir() {
				return nil, fmt.Errorf("%w: %s is not a directory", ErrUnsupportedFile, d)
			}

			break
		}

		if !os.IsNotExist(err) {
			return nil, w.fail(d, "stat", err)
		}

		missing = append([]string{d}, missing...)
	}

	for i, d := range missing {
		err := w.rt.Mkdir(d, defaultDirMode)
		if err != nil {
			w.unmake(missing[:i])

			return nil, w.fail(d, "create", err)
		}
	}

	return missing, nil
}

// unmake removes directories ensureDir made, innermost first; one that is no longer empty stays.
func (w *workspace) unmake(made []string) {
	for _, d := range slices.Backward(made) {
		_ = w.rt.Remove(d) // best-effort cleanup; the file may already be gone
	}
}

// syncDir fsyncs a directory of the workspace; it is best effort, since some file systems refuse it.
func (w *workspace) syncDir(rel string) {
	d, err := w.rt.Open(rel)
	if err != nil {
		return
	}

	_ = d.Sync()  // best effort; the data is already written
	_ = d.Close() // nothing to do if close fails after the data is written
}
