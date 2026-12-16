// Package store keeps per-turn checkpoints of the files an agent changes: the content each file had before the turn
// first touched it, and the content the agent left.
package store

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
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

	err = s.keep(h, snap.data)
	if err != nil {
		return state{}, fmt.Errorf("keep %s: %w", path, err)
	}

	return state{hash: h, mode: snap.mode}, nil
}

// keep puts data in the blobs under its hash h unless the blob is already there.
func (s *Store) keep(h string, data []byte) error {
	_, err := os.Stat(s.blob(h))
	if err == nil {
		return nil
	}

	if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("stat blob %s: %w", h, err)
	}

	return writeDurable(filepath.Join(s.dir, blobDir), h, data)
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

// collectBlobs removes blobs no index entry names and leftover temporary files.
func (s *Store) collectBlobs() error {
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

// Completion describes an argument offered for a checkpoint command.
type Completion struct {
	// Value is the text inserted by completion.
	Value string
	// Description explains the offered argument.
	Description string
}

// ForceCompletions offers force while its single argument is unfinished.
func ForceCompletions(prefix string) []Completion {
	prefix = strings.ToLower(prefix)
	//nolint:gocritic // The typed text is the prefix of the candidate.
	if strings.ContainsAny(prefix, " \t\n\r") || prefix == "force" || !strings.HasPrefix("force", prefix) {
		return nil
	}

	return []Completion{{Value: "force", Description: "Skip the changed-since check"}}
}

// RestoreCompletions offers live turn IDs and then the optional force argument.
func RestoreCompletions(prefix string, turns []TurnInfo) []Completion {
	id, rest, hasSpace := strings.Cut(prefix, " ")
	if !hasSpace {
		return turnCompletions(id, turns)
	}

	valid := false

	for _, turn := range turns {
		if strings.TrimPrefix(id, "#") == strconv.Itoa(turn.ID) {
			valid = true

			break
		}
	}

	if !valid {
		return nil
	}

	options := ForceCompletions(rest)
	for i := range options {
		options[i].Value = id + " " + options[i].Value
	}

	return options
}

// turnCompletions offers the turns whose number starts with id, other than one the user already typed in full.
func turnCompletions(id string, turns []TurnInfo) []Completion {
	number := strings.TrimPrefix(strings.ToLower(id), "#")

	var out []Completion

	for _, turn := range turns {
		value := strconv.Itoa(turn.ID)
		if !strings.HasPrefix(value, number) {
			continue
		}

		if strings.HasPrefix(id, "#") {
			value = "#" + value
		}

		if strings.EqualFold(value, id) {
			continue
		}

		out = append(out, Completion{Value: value, Description: turn.Label})
	}

	return out
}

const (
	dirMode  = 0o700
	fileMode = 0o600
)

// writeDurable replaces dir/name with data so that a crash leaves either the old file or the new one, whole: it writes
// a temporary file in dir, fsyncs it, renames it over name and fsyncs dir.
func writeDurable(dir, name string, data []byte) error {
	f, err := os.CreateTemp(dir, name+".tmp-*")
	if err != nil {
		return err
	}

	tmp := f.Name()

	err = writeSynced(f, data, fileMode)
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return err
	}

	err = os.Rename(tmp, filepath.Join(dir, name))
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return err
	}

	syncDir(dir)

	return nil
}

// writeSynced writes data to f, sets its mode, fsyncs and closes it.
func writeSynced(f *os.File, data []byte, mode os.FileMode) error {
	_, err := f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}

	if err == nil {
		err = f.Sync()
	}

	closeErr := f.Close()

	if err != nil {
		return err
	}

	return closeErr
}

func syncDir(dir string) {
	d, err := os.Open(dir) //nolint:gosec // the store's own directory
	if err != nil {
		return
	}

	_ = d.Sync()  // best effort; the data is already written
	_ = d.Close() // nothing to do if close fails after the data is written
}

// ErrTooLarge is returned for a file over [MaxFileSize].
var ErrTooLarge = errors.New("file too large to checkpoint")

// ErrBinary is returned for a file with a NUL byte in its first [binaryScan] bytes.
var ErrBinary = errors.New("binary file")

// ErrBaselineLimit is returned when a baseline scan exceeds its file or byte limit.
var ErrBaselineLimit = errors.New("baseline limit exceeded")

// ErrUnsupportedFile is returned for anything that is not a regular file, such as a directory, a symlink or a device.
var ErrUnsupportedFile = errors.New("unsupported file type")

// ErrOutsideWorkspace is returned for a path that is not inside the workspace, lexically or through a symlink.
var ErrOutsideWorkspace = errors.New("path outside workspace")

// ErrChanged is returned when a file was replaced while the store was reading it.
var ErrChanged = errors.New("file changed while it was read")

// ErrCorrupt is returned for a stored blob that is missing or does not match its hash.
var ErrCorrupt = errors.New("stored content is missing or corrupt")

// ErrIndexInvalid is returned by [Open] for an index that names a bad hash or a path outside the workspace.
var ErrIndexInvalid = errors.New("invalid checkpoint index")

// ErrIncomplete is returned when a turn has a file whose after state could not be recorded, so no restore is safe.
var ErrIncomplete = errors.New("checkpoint has an incomplete after state")

// ErrConflict is returned when files changed since the agent left them; force restores anyway.
var ErrConflict = errors.New("files changed since the agent edited them")

// ErrNothingToUndo is returned when no turn has changes left to restore.
var ErrNothingToUndo = errors.New("nothing to undo")

// ErrNothingToRedo is returned when no undo is left to reapply.
var ErrNothingToRedo = errors.New("nothing to redo")

// ErrUnknownTurn is returned for an id that is not among the turns an undo can restore.
var ErrUnknownTurn = errors.New("no such checkpoint")

// ErrRollback is returned together with the cause when a restore failed and putting back the files it had already
// written failed too; the error names the files left changed.
var ErrRollback = errors.New("rollback failed, files left changed")

// ErrIndexNotSaved is returned when a restore wrote the files but could not save the index; the files were put back.
var ErrIndexNotSaved = errors.New("index not saved, files put back")

// Import copies the checkpoints of pigpen's pig-checkpoints store in src into dst when dst has none yet, and reports
// whether it did.
func Import(dst, src string) (bool, error) {
	if exists(filepath.Join(dst, indexFile)) || !exists(filepath.Join(src, indexFile)) {
		return false, nil
	}

	_, err := loadIndex(src)
	if err != nil {
		return false, fmt.Errorf("import %s: %w", src, err)
	}

	blobs, err := os.ReadDir(filepath.Join(src, blobDir))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return false, fmt.Errorf("import %s: %w", src, err)
	}

	err = os.MkdirAll(filepath.Join(dst, blobDir), dirMode)
	if err != nil {
		return false, fmt.Errorf("import into %s: %w", dst, err)
	}

	for _, blob := range blobs {
		if !blob.Type().IsRegular() {
			continue
		}

		err = copyFile(filepath.Join(dst, blobDir, blob.Name()), filepath.Join(src, blobDir, blob.Name()))
		if err != nil {
			return false, fmt.Errorf("import %s: %w", src, err)
		}
	}

	// The index goes last, so an import cut short leaves no index and runs again on the next open.
	err = copyFile(filepath.Join(dst, indexFile), filepath.Join(src, indexFile))
	if err != nil {
		return false, fmt.Errorf("import %s: %w", src, err)
	}

	return true, nil
}

// blobDir is the directory of a store that holds the content blobs.
const blobDir = "blobs"

func exists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

// copyFile writes the content of src to dst with the store's file mode.
func copyFile(dst, src string) error {
	data, err := os.ReadFile(src) //nolint:gosec // a file of the user's own pigpen store
	if err != nil {
		return fmt.Errorf("read %s: %w", src, err)
	}

	// dst is inside the store directory, named by a blob or the index.
	err = os.WriteFile(dst, data, fileMode) //nolint:gosec // see above
	if err != nil {
		return fmt.Errorf("write %s: %w", dst, err)
	}

	return nil
}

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

// Begin opens a new turn; files touched from now on belong to it. An empty turn is dropped when the next begins.
func (s *Store) Begin(label string) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.current >= 0 && s.idx.Turns[s.current].empty() && s.pins[s.idx.Turns[s.current].ID] == 0 {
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
		return t.ID, errors.Join(err, s.skipCause(t, path, err))
	}

	t.Files = append(t.Files, File{Path: path, Before: st.hash, After: st.hash, BeforeMode: st.mode, AfterMode: st.mode})
	s.idx.Redo = nil

	err = s.save()
	if err != nil {
		return t.ID, err
	}

	return t.ID, s.collectBlobs()
}

// After records what the agent left at path in the turn with id turn, for the conflict check on undo; turn 0 means the
// open turn.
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
func (s *Store) skipCause(t *Turn, path string, cause error) error {
	if !appendSkip(t, "", path, reason(cause)) {
		return nil
	}

	return s.save()
}

// Skip records that path was not kept for tool with reason shown to the user, in the turn with id turn (0 is the
// open turn), and saves.
func (s *Store) Skip(turn int, tool, path, reason string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	t := s.turn(turn)
	if t == nil || !appendSkip(t, tool, path, reason) {
		return nil
	}

	return s.save()
}

// appendSkip adds one skipped entry unless the turn already has the same one, and reports whether it added it.
func appendSkip(t *Turn, tool, path, reason string) bool {
	if slices.ContainsFunc(t.Skipped, func(k Skip) bool {
		return k.Path == path && k.Tool == tool && k.Reason == reason
	}) {
		return false
	}

	t.Skipped = append(t.Skipped, Skip{Path: path, Tool: tool, Reason: reason})

	return true
}

// reason is cause in the words the report shows.
func reason(cause error) string {
	switch {
	case errors.Is(cause, ErrOutsideWorkspace):
		return "outside the workspace"
	case errors.Is(cause, ErrTooLarge):
		return "too large to keep"
	case errors.Is(cause, ErrBinary):
		return "binary file"
	case errors.Is(cause, ErrUnsupportedFile):
		return "not a regular file"
	case errors.Is(cause, ErrChanged):
		return "changed while it was read"
	default:
		return cause.Error()
	}
}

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

// plan checks turn t against what is on disk and lists the files that changed since the agent left them.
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

// apply puts every target in place, one rename (or removal) per file.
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

// NoPrompt labels a turn that began without a prompt.
const NoPrompt = "(no prompt)"

// Store is the checkpoints of one session. Its methods are safe for concurrent use.
type Store struct {
	// dir holds index.json and the content blobs, named by hash.
	dir string
	ws  *workspace
	// storeRel is dir relative to the workspace root when it lies inside it, slash-separated; "" otherwise.
	storeRel string

	// mu guards idx and current.
	mu sync.Mutex
	// idx is the index, saved after each change.
	idx index
	// current is the index into idx.Turns of the open turn; -1 when none.
	current int
	// pins counts pending tool results per turn id, so Begin keeps an empty turn that still expects one.
	pins map[int]int

	// afterApply is a test seam: it runs once the files of a restore are replaced and before the index is saved.
	afterApply func()
}

// Open loads the store in dir for the workspace at root, creating it when missing.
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

	return &Store{dir: dir, ws: ws, storeRel: storeRel(ws, dir), idx: idx, current: -1}, nil
}

// storeRel is dir relative to the workspace root, slash-separated, when it lies inside it; "" otherwise.
func storeRel(ws *workspace, dir string) string {
	resolved, err := filepath.EvalSymlinks(dir)
	if err != nil {
		resolved, err = filepath.Abs(dir)
		if err != nil {
			return ""
		}
	}

	rel, err := filepath.Rel(ws.resolved, resolved)
	if err != nil || rel == "." || !filepath.IsLocal(rel) {
		return ""
	}

	return filepath.ToSlash(rel)
}

// Close releases the workspace directory the store holds open.
func (s *Store) Close() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.ws.rt.Close()
}

// TurnID returns the id of the open turn, opening one without a prompt when none is open.
func (s *Store) TurnID() int {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.current < 0 {
		s.open(NoPrompt)
	}

	return s.idx.Turns[s.current].ID
}

// Pin keeps turn from being dropped as empty when a newer turn begins, while its tool result is pending. Every Pin
// needs one [Store.Unpin].
func (s *Store) Pin(turn int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.pins == nil {
		s.pins = make(map[int]int)
	}

	s.pins[turn]++
}

// Unpin releases one pin on turn.
func (s *Store) Unpin(turn int) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.pins[turn] <= 1 {
		delete(s.pins, turn)

		return
	}

	s.pins[turn]--
}

// Collect removes blobs that no turn references.
func (s *Store) Collect() error {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.collectBlobs()
}

// Change is what a turn did to one file.
type Change string

// The changes a [FileInfo] reports.
const (
	// Created marks a file created by the turn.
	Created Change = "created"
	// Modified marks a file changed by the turn.
	Modified Change = "modified"
	// Deleted marks a file removed by the turn.
	Deleted Change = "deleted"
	// Unchanged marks a file left unchanged.
	Unchanged Change = "unchanged"
)

// FileInfo is one file of a turn as the UI lists it.
type FileInfo struct {
	Path string
	// Change is what the turn did to the file.
	Change Change
	// Size is the bytes of the content the agent left, or of the content it removed for a deleted file.
	Size int64
	// Incomplete means the content the agent left could not be recorded, so the turn cannot be restored.
	Incomplete bool
	// Tool names the tool that changed the file when it is not an edit or write, such as "bash".
	Tool string
	// Before and After are the kept contents before the turn and as the agent left the file, as paths of the store's
	// blobs; "" for a file that did not exist, and After "" too when the content was not recorded. A diff reads them.
	Before, After string
}

// TurnInfo is a turn as the UI lists it.
type TurnInfo struct {
	// ID identifies the turn.
	ID int
	// Label contains the prompt label.
	Label string
	// Time records when the turn began.
	Time time.Time
	// Files lists the files in the turn.
	Files []FileInfo
	// Skipped are the files the turn changed that were not kept, with the reason.
	Skipped []Skip
	// Size is the sum of the files' sizes.
	Size int64
}

// Summary is the turns an undo can restore or pass (those with files or skipped files), oldest first. Undone is the
// turns a redo can reapply, in the order redo takes them (the newest undo first).
type Summary struct {
	// Turns lists available turns oldest first.
	Turns []TurnInfo
	// Undone lists turns in redo order.
	Undone []TurnInfo
}

// Summary lists the turns with changes and the undone ones, with the size and change of each file.
func (s *Store) Summary() Summary {
	s.mu.Lock()
	defer s.mu.Unlock()

	var out Summary

	for _, t := range s.idx.Turns {
		if !t.empty() {
			out.Turns = append(out.Turns, s.info(t))
		}
	}

	for _, t := range slices.Backward(s.idx.Redo) {
		out.Undone = append(out.Undone, s.info(t))
	}

	return out
}

// info describes t. The caller holds mu.
func (s *Store) info(t Turn) TurnInfo {
	out := TurnInfo{
		ID: t.ID, Label: t.Label, Time: t.Time, Files: make([]FileInfo, 0, len(t.Files)), Skipped: slices.Clone(t.Skipped),
	}

	for _, f := range t.Files {
		fi := FileInfo{
			Path: f.Path, Change: changeOf(f), Size: s.size(f.After), Incomplete: f.Incomplete, Tool: f.Tool,
			Before: s.blobPath(f.Before), After: s.blobPath(f.After),
		}
		if f.Incomplete {
			fi.After = ""
		}

		if f.After == absent {
			fi.Size = s.size(f.Before)
		}

		out.Files = append(out.Files, fi)
		out.Size += fi.Size
	}

	return out
}

func changeOf(f File) Change {
	switch {
	case f.Before == f.After:
		return Unchanged
	case f.Before == absent:
		return Created
	case f.After == absent:
		return Deleted
	default:
		return Modified
	}
}

// File is one file in a turn.
type File struct {
	Path string `json:"path"`
	// Before is the hash of the content before the turn first touched the file; empty when it did not exist.
	Before string `json:"before"`
	// After is the hash the agent last left; empty when it deleted the file or never wrote it.
	After string `json:"after"`
	// Incomplete means the after state could not be recorded, so the turn cannot be restored.
	Incomplete bool `json:"incomplete,omitempty"`
	// BeforeMode records the original file mode.
	BeforeMode fs.FileMode `json:"beforeMode,omitempty"`
	// AfterMode records the resulting file mode.
	AfterMode fs.FileMode `json:"afterMode,omitempty"`
	// Tool names the tool that changed the file when it is not an edit or write, such as "bash".
	Tool string `json:"tool,omitempty"`
}

// Skip is a file a tool changed that the store refused to keep, with the reason shown to the user.
type Skip struct {
	// Path is the file's absolute path as the tool named it.
	Path string `json:"path"`
	// Reason explains why the file was skipped.
	Reason string `json:"reason"`
	// Tool names the tool that changed the file when it is not an edit or write, such as "bash".
	Tool string `json:"tool,omitempty"`
}

// Turn is the files one prompt changed.
type Turn struct {
	// ID numbers turns from 1 in the order they began.
	ID int `json:"id"`
	// Label is the start of the prompt, one line.
	Label string `json:"label"`
	// Time is when the turn began.
	Time time.Time `json:"time"`
	// Files are the files the turn changed, in the order it first touched them.
	Files []File `json:"files"`
	// Skipped are the files the turn changed that were not kept.
	Skipped []Skip `json:"skipped,omitempty"`
}

// empty reports whether the turn recorded nothing at all.
func (t Turn) empty() bool { return len(t.Files) == 0 && len(t.Skipped) == 0 }

// Undo restores the files of the newest turn with changes.
func (s *Store) Undo(force bool) (Turn, []Conflict, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.undoNewest(force)
}

// UndoTo undoes the newest turns, newest first, until the turn with id is undone too (or, for a turn that kept nothing,
// until none newer is left), and returns the turns it undid.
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

// swap restores turn t and, when that worked, moves it between the stacks with move and saves the index.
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

const (
	// MaxFileSize is the largest file checkpointed, in bytes; a bigger one is skipped and reported.
	MaxFileSize = 16 << 20

	mibShift = 20
)

// workspace is the directory tree the store may touch.
type workspace struct {
	// abs is the root as given, cleaned; resolved is the same directory with symlinks resolved.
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

// rel is path relative to the root.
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

// read returns the regular file at path.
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
