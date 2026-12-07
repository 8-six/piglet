package store

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

const (
	// MaxFileSize is the largest file checkpointed, in bytes; a bigger one is skipped and reported.
	MaxFileSize = 16 << 20

	mibShift = 20
)

// workspace is the directory tree the store may touch. Every file operation goes through [os.Root], which resolves each
// path component relative to an open directory and refuses a symlink that leaves the tree. A symlink swapped in between
// a check and its use therefore fails closed in the kernel instead of redirecting a write.
type workspace struct {
	// abs is the root as given, cleaned; resolved is the same directory with symlinks resolved. A path is accepted
	// under either, because tools name files under the working directory as the user typed it.
	abs, resolved string
	rt            *os.Root
}

// snapshot is a file's content as read from the workspace.
type snapshot struct {
	data   []byte
	mode   fs.FileMode
	exists bool
}

func openWorkspace(root string) (*workspace, error) {
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}

	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return nil, fmt.Errorf("resolve workspace: %w", err)
	}

	rt, err := os.OpenRoot(resolved)
	if err != nil {
		return nil, fmt.Errorf("open workspace: %w", err)
	}

	return &workspace{abs: abs, resolved: resolved, rt: rt}, nil
}

// rel is path relative to the root. The path must be absolute, clean and inside the root; no file system is consulted,
// so symlinks are left to [os.Root].
func (w *workspace) rel(path string) (string, error) {
	if !filepath.IsAbs(path) || filepath.Clean(path) != path {
		return "", fmt.Errorf("%w: %s", ErrOutsideWorkspace, path)
	}

	for _, base := range []string{w.abs, w.resolved} {
		r, err := filepath.Rel(base, path)
		if err == nil && r != "." && filepath.IsLocal(r) {
			return r, nil
		}
	}

	return "", fmt.Errorf("%w: %s", ErrOutsideWorkspace, path)
}

// read returns the regular file at path. A missing file is not an error. It looks at the file with Lstat, opens it, and
// compares the two so a file replaced in between is refused.
func (w *workspace) read(path string) (snapshot, error) {
	rel, err := w.rel(path)
	if err != nil {
		return snapshot{}, err
	}

	info, err := w.rt.Lstat(rel)
	if errors.Is(err, fs.ErrNotExist) {
		return snapshot{}, nil
	}

	if err != nil {
		return snapshot{}, w.fail(path, "stat", err)
	}

	if !info.Mode().IsRegular() {
		return snapshot{}, fmt.Errorf("%w: %s", ErrUnsupportedFile, path)
	}

	if info.Size() > MaxFileSize {
		return snapshot{}, fmt.Errorf("%w: %s (%d MiB)", ErrTooLarge, path, info.Size()>>mibShift)
	}

	f, err := w.rt.Open(rel)
	if err != nil {
		return snapshot{}, w.fail(path, "open", err)
	}

	defer func() { _ = f.Close() }()

	opened, err := f.Stat()
	if err != nil {
		return snapshot{}, fmt.Errorf("stat %s: %w", path, err)
	}

	if !os.SameFile(info, opened) {
		return snapshot{}, fmt.Errorf("%w: %s", ErrChanged, path)
	}

	data, err := io.ReadAll(io.LimitReader(f, MaxFileSize+1))
	if err != nil {
		return snapshot{}, fmt.Errorf("read %s: %w", path, err)
	}

	if len(data) > MaxFileSize {
		return snapshot{}, fmt.Errorf("%w: %s", ErrTooLarge, path)
	}

	return snapshot{data: data, mode: info.Mode().Perm(), exists: true}, nil
}

// remove deletes the file at rel; a file that is already gone is fine.
func (w *workspace) remove(rel string) error {
	err := w.rt.Remove(rel)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return w.fail(rel, "remove", err)
	}

	return nil
}

// fail wraps err, naming the path, and turns a refused escape into [ErrOutsideWorkspace].
func (w *workspace) fail(path, doing string, err error) error {
	if strings.Contains(err.Error(), "path escapes from parent") {
		return fmt.Errorf("%w: %s", ErrOutsideWorkspace, path)
	}

	return fmt.Errorf("%s %s: %w", doing, path, err)
}
