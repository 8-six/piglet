package store

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"
)

func openTestStore(t *testing.T) (*Store, string) {
	t.Helper()

	base := t.TempDir()
	root := filepath.Join(base, "work")
	dir := filepath.Join(base, "store")

	err := os.MkdirAll(root, 0o750)
	if err != nil {
		t.Fatal(err)
	}

	st, err := Open(dir, root)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = st.Close() })

	return st, root
}

func writeTestFile(t *testing.T, path, data string) {
	t.Helper()

	err := os.MkdirAll(filepath.Dir(path), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(path, []byte(data), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()

	data, err := os.ReadFile(path) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}

	return string(data)
}

func blobCount(t *testing.T, st *Store) int {
	t.Helper()

	entries, err := os.ReadDir(filepath.Join(st.dir, blobDir))
	if err != nil {
		t.Fatal(err)
	}

	return len(entries)
}

func filesByPath(t *testing.T, st *Store) map[string]FileInfo {
	t.Helper()

	sum := st.Summary()
	if len(sum.Turns) != 1 {
		t.Fatalf("turns = %d; want 1", len(sum.Turns))
	}

	out := make(map[string]FileInfo, len(sum.Turns[0].Files))
	for _, f := range sum.Turns[0].Files {
		out[filepath.Base(f.Path)] = f
	}

	return out
}

//nolint:cyclop,gocognit,funlen // one end-to-end scenario checks created, modified, deleted, undo and redo
func TestBaselineDiffCreatedModifiedDeletedAndUndo(t *testing.T) {
	st, root := openTestStore(t)
	writeTestFile(t, filepath.Join(root, "a.txt"), "v0\n")
	writeTestFile(t, filepath.Join(root, "b.txt"), "gone\n")
	st.Begin("prompt")

	turn := st.TurnID()

	base, err := st.Baseline(0, 0)
	if err != nil {
		t.Fatal(err)
	}

	if blobCount(t, st) != 0 {
		t.Fatalf("baseline wrote blobs: %d", blobCount(t, st))
	}

	writeTestFile(t, filepath.Join(root, "a.txt"), "v1\n")
	writeTestFile(t, filepath.Join(root, "c.txt"), "new\n")

	err = os.Remove(filepath.Join(root, "b.txt"))
	if err != nil {
		t.Fatal(err)
	}

	err = st.Diff(turn, base, "bash")
	if err != nil {
		t.Fatal(err)
	}

	files := filesByPath(t, st)
	if len(files) != 3 {
		t.Fatalf("files = %d; want 3", len(files))
	}

	want := map[string]struct {
		change        Change
		before, after bool
	}{
		"a.txt": {Modified, true, true},
		"c.txt": {Created, false, true},
		"b.txt": {Deleted, true, false},
	}

	for name, w := range want {
		f := files[name]
		if f.Change != w.change || f.Tool != "bash" || (f.Before != "") != w.before || (f.After != "") != w.after {
			t.Fatalf("%s = %+v; want %+v", name, f, w)
		}
	}

	if blobCount(t, st) != 4 {
		t.Fatalf("blobs = %d; want 4", blobCount(t, st))
	}

	_, _, err = st.Undo(false)
	if err != nil {
		t.Fatal(err)
	}

	if readTestFile(t, filepath.Join(root, "a.txt")) != "v0\n" ||
		readTestFile(t, filepath.Join(root, "b.txt")) != "gone\n" {
		t.Fatal("undo left wrong files")
	}

	_, err = os.Stat(filepath.Join(root, "c.txt"))
	if !os.IsNotExist(err) {
		t.Fatalf("c.txt survived undo: %v", err)
	}

	_, _, err = st.Redo(false)
	if err != nil {
		t.Fatal(err)
	}

	if readTestFile(t, filepath.Join(root, "a.txt")) != "v1\n" ||
		readTestFile(t, filepath.Join(root, "c.txt")) != "new\n" {
		t.Fatal("redo left wrong files")
	}

	_, err = os.Stat(filepath.Join(root, "b.txt"))
	if !os.IsNotExist(err) {
		t.Fatalf("b.txt survived redo: %v", err)
	}
}

func TestBaselineNoChangeAndSameContent(t *testing.T) {
	st, root := openTestStore(t)
	path := filepath.Join(root, "same.txt")
	writeTestFile(t, path, "same\n")
	st.Begin("prompt")

	turn := st.TurnID()

	base, err := st.Baseline(0, 0)
	if err != nil {
		t.Fatal(err)
	}

	later := time.Now().Add(2 * time.Second)

	err = os.Chtimes(path, later, later)
	if err != nil {
		t.Fatal(err)
	}

	err = st.Diff(turn, base, "bash")
	if err != nil {
		t.Fatal(err)
	}

	if len(st.Summary().Turns) != 0 {
		t.Fatalf("same content recorded: %+v", st.Summary().Turns)
	}

	if blobCount(t, st) != 0 {
		t.Fatalf("blobs = %d; want 0", blobCount(t, st))
	}
}

//nolint:cyclop,gocognit,funlen // grouped scenarios for each non-checkpointable file kind
func TestBaselineSkipsBinaryLargeAndSymlink(t *testing.T) {
	t.Run("binary modified", func(t *testing.T) {
		st, root := openTestStore(t)
		path := filepath.Join(root, "bin.dat")
		writeTestFile(t, path, "text\n")
		st.Begin("prompt")

		turn := st.TurnID()

		base, err := st.Baseline(0, 0)
		if err != nil {
			t.Fatal(err)
		}

		writeTestFile(t, path, "bad\x00data")

		err = st.Diff(turn, base, "bash")
		if err != nil {
			t.Fatal(err)
		}

		checkSkip(t, st, "bin.dat", "binary file")
	})

	t.Run("large created", func(t *testing.T) {
		st, root := openTestStore(t)
		st.Begin("prompt")

		turn := st.TurnID()

		base, err := st.Baseline(0, 0)
		if err != nil {
			t.Fatal(err)
		}

		path := filepath.Join(root, "big.bin")

		f, err := os.Create(path) //nolint:gosec // test file
		if err != nil {
			t.Fatal(err)
		}

		err = f.Truncate(MaxFileSize + 1)
		if err != nil {
			t.Fatal(err)
		}

		_ = f.Close()

		err = st.Diff(turn, base, "bash")
		if err != nil {
			t.Fatal(err)
		}

		checkSkip(t, st, "big.bin", "too large to keep")
	})

	t.Run("symlink created", func(t *testing.T) {
		st, root := openTestStore(t)
		st.Begin("prompt")

		turn := st.TurnID()

		base, err := st.Baseline(0, 0)
		if err != nil {
			t.Fatal(err)
		}

		err = os.Symlink("target", filepath.Join(root, "link"))
		if err != nil {
			t.Fatal(err)
		}

		err = st.Diff(turn, base, "bash")
		if err != nil {
			t.Fatal(err)
		}

		checkSkip(t, st, "link", "not a regular file")
	})

	t.Run("file replaced by symlink", func(t *testing.T) {
		st, root := openTestStore(t)
		path := filepath.Join(root, "a.txt")
		writeTestFile(t, path, "text\n")
		st.Begin("prompt")

		turn := st.TurnID()

		base, err := st.Baseline(0, 0)
		if err != nil {
			t.Fatal(err)
		}

		err = os.Remove(path)
		if err != nil {
			t.Fatal(err)
		}

		err = os.Symlink("other", path)
		if err != nil {
			t.Fatal(err)
		}

		err = st.Diff(turn, base, "bash")
		if err != nil {
			t.Fatal(err)
		}

		checkSkip(t, st, "a.txt", "not a regular file")
	})
}

func checkSkip(t *testing.T, st *Store, name, reason string) {
	t.Helper()

	sum := st.Summary()
	if len(sum.Turns) != 1 {
		t.Fatalf("turns = %d; want 1", len(sum.Turns))
	}

	for _, k := range sum.Turns[0].Skipped {
		if filepath.Base(k.Path) == name && k.Tool == "bash" && k.Reason == reason {
			return
		}
	}

	t.Fatalf("skipped = %+v; want %s bash %s", sum.Turns[0].Skipped, name, reason)
}

func TestBaselineIneligibleUnchangedIgnored(t *testing.T) {
	st, root := openTestStore(t)
	bin := filepath.Join(root, "bin.dat")
	writeTestFile(t, bin, "bad\x00data")

	big := filepath.Join(root, "big.bin")

	f, err := os.Create(big) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}

	err = f.Truncate(MaxFileSize + 1)
	if err != nil {
		t.Fatal(err)
	}

	_ = f.Close()

	st.Begin("prompt")

	turn := st.TurnID()

	base, err := st.Baseline(0, 0)
	if err != nil {
		t.Fatal(err)
	}

	err = st.Diff(turn, base, "bash")
	if err != nil {
		t.Fatal(err)
	}

	if len(st.Summary().Turns) != 0 {
		t.Fatalf("unchanged ineligible files recorded: %+v", st.Summary().Turns)
	}

	writeTestFile(t, bin, "bad\x00changed")

	err = st.Diff(turn, base, "bash")
	if err != nil {
		t.Fatal(err)
	}

	checkSkip(t, st, "bin.dat", "binary file")
}

func TestBaselineLimits(t *testing.T) {
	st, root := openTestStore(t)
	writeTestFile(t, filepath.Join(root, "a.txt"), "a\n")
	writeTestFile(t, filepath.Join(root, "b.txt"), "b\n")
	writeTestFile(t, filepath.Join(root, "c.txt"), "c\n")

	_, err := st.Baseline(2, 0)
	if !errors.Is(err, ErrBaselineLimit) {
		t.Fatalf("file limit error = %v; want ErrBaselineLimit", err)
	}

	if blobCount(t, st) != 0 {
		t.Fatal("limit wrote blobs")
	}

	_, err = st.Baseline(0, 4)
	if !errors.Is(err, ErrBaselineLimit) {
		t.Fatalf("byte limit error = %v; want ErrBaselineLimit", err)
	}

	if blobCount(t, st) != 0 {
		t.Fatal("byte limit wrote blobs")
	}
}

func TestBaselineConflictAndForce(t *testing.T) {
	st, root := openTestStore(t)
	path := filepath.Join(root, "f.txt")
	writeTestFile(t, path, "v0\n")
	st.Begin("prompt")

	turn := st.TurnID()

	base, err := st.Baseline(0, 0)
	if err != nil {
		t.Fatal(err)
	}

	writeTestFile(t, path, "v1\n")

	err = st.Diff(turn, base, "bash")
	if err != nil {
		t.Fatal(err)
	}

	writeTestFile(t, path, "v2\n")

	_, _, err = st.Undo(false)
	if !errors.Is(err, ErrConflict) {
		t.Fatalf("undo = %v; want ErrConflict", err)
	}

	if readTestFile(t, path) != "v2\n" {
		t.Fatal("conflicting undo changed the file")
	}

	_, _, err = st.Undo(true)
	if err != nil {
		t.Fatal(err)
	}

	if readTestFile(t, path) != "v0\n" {
		t.Fatalf("forced undo = %q", readTestFile(t, path))
	}
}

func TestBaselineExcludesGitPiAndStore(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "work")

	err := os.MkdirAll(root, 0o750)
	if err != nil {
		t.Fatal(err)
	}

	st, err := Open(filepath.Join(root, "state"), root)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = st.Close() })

	writeTestFile(t, filepath.Join(root, ".git", "config"), "git\n")
	writeTestFile(t, filepath.Join(root, "sub", ".git", "head"), "git\n")
	writeTestFile(t, filepath.Join(root, ".pi", "settings.json"), "{}\n")
	writeTestFile(t, filepath.Join(root, "state", "extra"), "own\n")
	writeTestFile(t, filepath.Join(root, "kept.txt"), "v0\n")
	st.Begin("prompt")

	turn := st.TurnID()

	bl, err := st.Baseline(0, 0)
	if err != nil {
		t.Fatal(err)
	}

	writeTestFile(t, filepath.Join(root, ".git", "config"), "changed\n")
	writeTestFile(t, filepath.Join(root, "sub", ".git", "head"), "changed\n")
	writeTestFile(t, filepath.Join(root, ".pi", "settings.json"), "{\"x\":1}\n")
	writeTestFile(t, filepath.Join(root, "state", "extra"), "changed\n")

	err = st.Diff(turn, bl, "bash")
	if err != nil {
		t.Fatal(err)
	}

	if len(st.Summary().Turns) != 0 {
		t.Fatalf("excluded paths recorded: %+v", st.Summary().Turns)
	}

	names := sortedKeys(bl.files)
	if !slices.Equal(names, []string{"kept.txt"}) {
		t.Fatalf("baseline files = %v; want [kept.txt]", names)
	}
}

func TestBaselineDiffIntoOlderTurn(t *testing.T) {
	st, root := openTestStore(t)
	path := filepath.Join(root, "f.txt")
	writeTestFile(t, path, "v0\n")

	st.Begin("first")
	first := st.TurnID()
	st.Pin(first)

	base, err := st.Baseline(0, 0)
	if err != nil {
		t.Fatal(err)
	}

	writeTestFile(t, path, "v1\n")
	st.Begin("second")

	err = st.Diff(first, base, "bash")
	if err != nil {
		t.Fatal(err)
	}

	st.Unpin(first)

	sum := st.Summary()
	if len(sum.Turns) != 1 || sum.Turns[0].ID != first {
		t.Fatalf("turns = %+v; want only first with the bash change", sum.Turns)
	}

	if len(sum.Turns[0].Files) != 1 || filepath.Base(sum.Turns[0].Files[0].Path) != "f.txt" {
		t.Fatalf("first turn files = %+v", sum.Turns[0].Files)
	}
}
