package store

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"slices"
	"time"
)

const (
	// MaxBaselineFiles is the default cap on regular files one bash baseline scans.
	MaxBaselineFiles = 4000
	// MaxBaselineBytes is the default cap on bytes one bash baseline reads and keeps in memory.
	MaxBaselineBytes = 64 << 20
	// binaryScan is the prefix checked for a NUL byte to call a file binary.
	binaryScan = 8 << 10
)

// Baseline is the workspace state captured before a bash call, kept in memory until [Store.Diff] commits it.
type Baseline struct {
	files map[string]baselineEntry
}

// baselineEntry is one scanned path: content and hash for a text file under [MaxFileSize], or the reason it cannot be
// checkpointed.
type baselineEntry struct {
	mode    fs.FileMode // permission bits
	kind    fs.FileMode // type bits; 0 for a regular file
	size    int64
	modTime time.Time
	hash    string
	data    []byte
	reason  string // empty for a baseline-eligible file
}

// scanned is one path found by a workspace walk.
type scanned struct {
	mode    fs.FileMode
	kind    fs.FileMode
	size    int64
	modTime time.Time
}

// Baseline captures the workspace before a bash call: every regular text file up to [MaxFileSize], plus the metadata
// of skipped symlinks, binary and oversized files so unchanged ones stay out of the diff. It fails with
// [ErrBaselineLimit] when the workspace has more than maxFiles regular files or more than maxBytes of content; zero
// uses [MaxBaselineFiles] and [MaxBaselineBytes]. No blob is written until [Store.Diff] commits a change.
func (s *Store) Baseline(maxFiles int, maxBytes int64) (*Baseline, error) {
	if maxFiles <= 0 {
		maxFiles = MaxBaselineFiles
	}

	if maxBytes <= 0 {
		maxBytes = MaxBaselineBytes
	}

	b := &Baseline{files: make(map[string]baselineEntry)}
	files, total := 0, int64(0)

	err := fs.WalkDir(s.ws.rt.FS(), ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if rel == "." {
			return nil
		}

		if entry.IsDir() {
			if s.skipDir(rel, entry.Name()) {
				return fs.SkipDir
			}

			return nil
		}

		nextFiles, nextTotal, err := b.add(s, rel, entry, files, total, maxFiles, maxBytes)
		files, total = nextFiles, nextTotal

		return err
	})
	if err != nil {
		return nil, err
	}

	return b, nil
}

// add records one walked path in b and returns the updated file count and byte count.
func (b *Baseline) add(
	s *Store, rel string, entry fs.DirEntry, files int, total int64, maxFiles int, maxBytes int64,
) (int, int64, error) {
	info, err := entry.Info()
	if err != nil {
		return files, total, fmt.Errorf("stat %s: %w", rel, err)
	}

	meta := baselineEntry{
		mode: info.Mode().Perm(), kind: info.Mode().Type(), size: info.Size(), modTime: info.ModTime(),
	}
	full := filepath.Join(s.ws.abs, filepath.FromSlash(rel))

	if !info.Mode().IsRegular() {
		meta.reason = reason(ErrUnsupportedFile)
		b.files[rel] = meta

		return files, total, nil
	}

	files++
	if files > maxFiles {
		return files, total, fmt.Errorf("%w: more than %d files", ErrBaselineLimit, maxFiles)
	}

	if info.Size() > MaxFileSize {
		meta.reason = reason(ErrTooLarge)
		b.files[rel] = meta

		return files, total, nil
	}

	snap, err := s.ws.read(full)
	if err != nil {
		return files, total, err
	}

	if !snap.exists {
		return files, total, nil
	}

	total += int64(len(snap.data))
	if total > maxBytes {
		return files, total, fmt.Errorf("%w: more than %d bytes", ErrBaselineLimit, maxBytes)
	}

	meta.mode, meta.size = snap.mode, int64(len(snap.data))
	if isBinary(snap.data) {
		meta.reason = reason(ErrBinary)
	} else {
		meta.hash, meta.data = hash(snap.data), snap.data
	}

	b.files[rel] = meta

	return files, total, nil
}

// skipDir reports whether walk skips directory rel with base name name: version control, agent config, and the
// store's own directory when it lies inside the workspace.
func (s *Store) skipDir(rel, name string) bool {
	if name == ".git" || name == ".pi" {
		return true
	}

	if s.storeRel == "" {
		return false
	}

	return rel == s.storeRel || stringsHasPrefixDir(rel, s.storeRel)
}

// stringsHasPrefixDir reports whether rel is inside dir, slash-separated.
func stringsHasPrefixDir(rel, dir string) bool {
	return len(rel) > len(dir) && rel[:len(dir)] == dir && rel[len(dir)] == '/'
}

// isBinary reports whether data starts with a NUL byte in its first [binaryScan] bytes.
func isBinary(data []byte) bool {
	return bytes.IndexByte(data[:min(len(data), binaryScan)], 0) >= 0
}

// Diff compares the workspace with base and records every created, modified or deleted file in the turn with id turn,
// marked with tool, with the same before/after blobs, modes and skipped entries an edit records. turn 0 is the open
// turn; changes never land in the open turn when turn names an older one. It writes no blob for unchanged files.
func (s *Store) Diff(turn int, base *Baseline, tool string) error {
	if base == nil {
		return nil
	}

	post, dirs, err := s.scan()
	if err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	t := s.turn(turn)
	if t == nil {
		return nil
	}

	files, skips, err := s.changes(base, post, dirs, tool)
	if err != nil {
		_ = s.collectBlobs() // the blobs written before the error belong to no saved turn

		return err
	}

	changed := applyChanges(t, files, skips)
	if !changed {
		return nil
	}

	if len(files) > 0 {
		s.idx.Redo = nil
	}

	err = s.save()
	if err != nil {
		return err
	}

	return s.collectBlobs()
}

// applyChanges adds files and skips to t and reports whether anything was new.
func applyChanges(t *Turn, files []File, skips []Skip) bool {
	changed := false

	for _, file := range files {
		applyFile(t, file)

		changed = true
	}

	for _, skip := range skips {
		if appendSkip(t, skip.Tool, skip.Path, skip.Reason) {
			changed = true
		}
	}

	return changed
}

// applyFile adds file to t or updates the after state of the file t already has, keeping the turn's first before.
func applyFile(t *Turn, file File) {
	i := slices.IndexFunc(t.Files, func(f File) bool { return f.Path == file.Path })
	if i < 0 {
		t.Files = append(t.Files, file)

		return
	}

	t.Files[i].After, t.Files[i].AfterMode, t.Files[i].Incomplete = file.After, file.AfterMode, false
	if file.Tool != "" {
		t.Files[i].Tool = file.Tool
	}
}

// scan walks the workspace and returns the metadata of every non-directory path and the paths of directories.
func (s *Store) scan() (map[string]scanned, map[string]bool, error) {
	post, dirs := make(map[string]scanned), make(map[string]bool)

	err := fs.WalkDir(s.ws.rt.FS(), ".", func(rel string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}

		if rel == "." {
			return nil
		}

		if entry.IsDir() {
			if s.skipDir(rel, entry.Name()) {
				return fs.SkipDir
			}

			dirs[rel] = true

			return nil
		}

		info, err := entry.Info()
		if err != nil {
			return fmt.Errorf("stat %s: %w", rel, err)
		}

		post[rel] = scanned{
			mode: info.Mode().Perm(), kind: info.Mode().Type(), size: info.Size(), modTime: info.ModTime(),
		}

		return nil
	})
	if err != nil {
		return nil, nil, err
	}

	return post, dirs, nil
}

// changes compares post with base and returns the files and skipped entries to record for tool.
func (s *Store) changes(
	base *Baseline, post map[string]scanned, dirs map[string]bool, tool string,
) ([]File, []Skip, error) {
	seen := make(map[string]bool, len(post))

	files, skips, err := s.diffPost(base, post, seen, tool)
	if err != nil {
		return nil, nil, err
	}

	moreFiles, moreSkips, err := s.diffMissing(base, seen, dirs, tool)
	if err != nil {
		return nil, nil, err
	}

	return append(files, moreFiles...), append(skips, moreSkips...), nil
}

// diffPost records paths present in post and marks the paths found in the baseline as seen.
func (s *Store) diffPost(
	base *Baseline, post map[string]scanned, seen map[string]bool, tool string,
) ([]File, []Skip, error) {
	var files []File

	var skips []Skip

	for _, rel := range sortedKeys(post) {
		full := filepath.Join(s.ws.abs, filepath.FromSlash(rel))
		cur := post[rel]

		prev, known := base.files[rel]

		var (
			file *File
			skip *Skip
			err  error
		)

		if known {
			seen[rel] = true
			file, skip, err = s.recordKnown(full, cur, prev, tool)
		} else {
			file, skip, err = s.recordNew(full, cur, tool)
		}

		if err != nil {
			return nil, nil, err
		}

		if file != nil {
			files = append(files, *file)
		}

		if skip != nil {
			skips = append(skips, *skip)
		}
	}

	return files, skips, nil
}

// diffMissing records baseline entries gone from the workspace and files replaced by directories.
func (s *Store) diffMissing(
	base *Baseline, seen, dirs map[string]bool, tool string,
) ([]File, []Skip, error) {
	var files []File

	var skips []Skip

	for _, rel := range sortedKeys(dirs) {
		if _, known := base.files[rel]; known && !seen[rel] {
			seen[rel] = true
			skips = append(skips, Skip{
				Path: filepath.Join(s.ws.abs, filepath.FromSlash(rel)), Tool: tool, Reason: reason(ErrUnsupportedFile),
			})
		}
	}

	for _, rel := range sortedKeys(base.files) {
		if seen[rel] {
			continue
		}

		full := filepath.Join(s.ws.abs, filepath.FromSlash(rel))
		prev := base.files[rel]

		if prev.reason != "" || prev.kind != 0 {
			skips = append(skips, Skip{Path: full, Tool: tool, Reason: prevSkipReason(prev)})

			continue
		}

		err := s.keep(prev.hash, prev.data)
		if err != nil {
			return nil, nil, err
		}

		files = append(files, File{Path: full, Before: prev.hash, BeforeMode: prev.mode, Tool: tool})
	}

	return files, skips, nil
}

// prevSkipReason is the reason a baseline-ineligible file cannot be checkpointed.
func prevSkipReason(prev baselineEntry) string {
	if prev.reason != "" {
		return prev.reason
	}

	return reason(ErrUnsupportedFile)
}

// recordNew records a path that was absent from the baseline, or returns a skip for it.
func (s *Store) recordNew(full string, cur scanned, tool string) (*File, *Skip, error) {
	if cur.kind != 0 {
		return nil, &Skip{Path: full, Tool: tool, Reason: reason(ErrUnsupportedFile)}, nil
	}

	snap, err := s.ws.read(full)
	if err != nil {
		return nil, &Skip{Path: full, Tool: tool, Reason: reason(err)}, nil
	}

	if !snap.exists {
		return nil, nil, nil
	}

	if isBinary(snap.data) {
		return nil, &Skip{Path: full, Tool: tool, Reason: reason(ErrBinary)}, nil
	}

	h := hash(snap.data)

	err = s.keep(h, snap.data)
	if err != nil {
		return nil, nil, err
	}

	return &File{Path: full, After: h, AfterMode: snap.mode, Tool: tool}, nil, nil
}

// sameMetadata reports whether cur has the baseline entry's type and size and modification time.
func sameMetadata(cur scanned, prev baselineEntry) bool {
	return cur.kind == prev.kind && cur.size == prev.size && cur.modTime.Equal(prev.modTime)
}

// recordKnown compares a path found in both the baseline and the workspace, and records it when its content changed.
func (s *Store) recordKnown(
	full string, cur scanned, prev baselineEntry, tool string,
) (*File, *Skip, error) {
	if prev.reason != "" || prev.kind != 0 || cur.kind != 0 {
		if sameMetadata(cur, prev) {
			return nil, nil, nil
		}

		return nil, &Skip{Path: full, Tool: tool, Reason: prevSkipReason(prev)}, nil
	}

	if sameMetadata(cur, prev) {
		return nil, nil, nil
	}

	return s.recordTextChange(full, prev, tool)
}

// recordTextChange reads a baseline text file whose metadata changed and records its new content when it differs.
func (s *Store) recordTextChange(full string, prev baselineEntry, tool string) (*File, *Skip, error) {
	snap, err := s.ws.read(full)
	if err != nil {
		if isSkipCause(err) {
			return nil, &Skip{Path: full, Tool: tool, Reason: reason(err)}, nil
		}

		return nil, nil, err
	}

	if !snap.exists {
		err = s.keep(prev.hash, prev.data)
		if err != nil {
			return nil, nil, err
		}

		return &File{Path: full, Before: prev.hash, BeforeMode: prev.mode, Tool: tool}, nil, nil
	}

	if isBinary(snap.data) {
		return nil, &Skip{Path: full, Tool: tool, Reason: reason(ErrBinary)}, nil
	}

	h := hash(snap.data)
	if h == prev.hash {
		return nil, nil, nil
	}

	err = s.keep(prev.hash, prev.data)
	if err != nil {
		return nil, nil, err
	}

	err = s.keep(h, snap.data)
	if err != nil {
		return nil, nil, err
	}

	return &File{
		Path: full, Before: prev.hash, After: h, BeforeMode: prev.mode, AfterMode: snap.mode, Tool: tool,
	}, nil, nil
}

// isSkipCause reports whether err is a per-file condition a bash diff records as a skipped entry.
func isSkipCause(err error) bool {
	return errors.Is(err, ErrTooLarge) || errors.Is(err, ErrUnsupportedFile) ||
		errors.Is(err, ErrChanged) || errors.Is(err, ErrOutsideWorkspace)
}

// sortedKeys returns the keys of m in lexical order.
func sortedKeys[V any](m map[string]V) []string {
	keys := make([]string, 0, len(m))
	for key := range m {
		keys = append(keys, key)
	}

	slices.Sort(keys)

	return keys
}
