package store

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writeTestFile(t *testing.T, path, data string) {
	t.Helper()

	err := os.WriteFile(path, []byte(data), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

func openTestStore(t *testing.T) (st *Store, root string) {
	t.Helper()

	base := t.TempDir()
	root = filepath.Join(base, "work")
	dir := filepath.Join(base, "store")

	err := os.MkdirAll(root, 0o750)
	if err != nil {
		t.Fatal(err)
	}

	st, err = Open(dir, root)
	if err != nil {
		t.Fatal(err)
	}

	t.Cleanup(func() { _ = st.Close() })

	return st, root
}

//nolint:funlen // fixture writes an old index and checks its load and undo
func TestLoadExistingIndexWithUnknownFields(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "work")
	dir := filepath.Join(base, "store")

	err := os.MkdirAll(root, 0o750)
	if err != nil {
		t.Fatal(err)
	}

	err = os.MkdirAll(filepath.Join(dir, blobDir), 0o750)
	if err != nil {
		t.Fatal(err)
	}

	path := filepath.Join(root, "a.txt")

	writeTestFile(t, path, "after\n")

	before, after := sha256.Sum256([]byte("before\n")), sha256.Sum256([]byte("after\n"))
	beforeHash, afterHash := hex.EncodeToString(before[:]), hex.EncodeToString(after[:])

	for h, data := range map[string]string{beforeHash: "before\n", afterHash: "after\n"} {
		writeTestFile(t, filepath.Join(dir, blobDir, h), data)
	}

	idx := map[string]any{
		"next": 2,
		"turns": []any{map[string]any{
			"id": 1, "label": "old prompt", "time": time.Now().Format(time.RFC3339),
			"files": []any{map[string]any{
				"path": path, "before": beforeHash, "after": afterHash, "beforeMode": 420, "afterMode": 420,
				"tool": "bash",
			}},
			"skipped": []any{map[string]any{"path": path, "reason": "binary file", "tool": "bash"}},
		}},
		"redo": nil,
	}

	data, err := json.Marshal(idx)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(filepath.Join(dir, indexFile), data, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	st, err := Open(dir, root)
	if err != nil {
		t.Fatal(err)
	}

	defer func() { _ = st.Close() }()

	sum := st.Summary()
	if len(sum.Turns) != 1 || len(sum.Turns[0].Files) != 1 {
		t.Fatalf("summary = %+v", sum)
	}

	_, _, err = st.Undo(false)
	if err != nil {
		t.Fatal(err)
	}

	got, err := os.ReadFile(path) //nolint:gosec // test file
	if err != nil {
		t.Fatal(err)
	}

	if string(got) != "before\n" {
		t.Fatalf("undo = %q; want before", got)
	}
}

func TestBeforeOutsideWorkspaceReturnsError(t *testing.T) {
	st, _ := openTestStore(t)
	outside := filepath.Join(t.TempDir(), "outside.txt")

	writeTestFile(t, outside, "x")
	st.Begin("prompt")

	_, err := st.Before(outside)
	if !errors.Is(err, ErrOutsideWorkspace) {
		t.Fatalf("Before error = %v; want ErrOutsideWorkspace", err)
	}

	if sum := st.Summary(); len(sum.Turns) != 0 {
		t.Fatalf("turns = %+v; want none", sum.Turns)
	}
}

func TestUndoConflictAndForce(t *testing.T) {
	st, root := openTestStore(t)
	path := filepath.Join(root, "a.txt")
	writeTestFile(t, path, "v0\n")
	st.Begin("prompt")

	turn, err := st.Before(path)
	if err != nil {
		t.Fatal(err)
	}

	writeTestFile(t, path, "v1\n")

	err = st.After(turn, path)
	if err != nil {
		t.Fatal(err)
	}

	writeTestFile(t, path, "user\n")

	_, conflicts, err := st.Undo(false)
	if !errors.Is(err, ErrConflict) || len(conflicts) != 1 || conflicts[0].Path != path {
		t.Fatalf("Undo = conflicts %+v err %v; want conflict on %s", conflicts, err, path)
	}

	got, readErr := os.ReadFile(path) //nolint:gosec // test file
	if readErr != nil || string(got) != "user\n" {
		t.Fatalf("after refused undo = %q, %v; want user", got, readErr)
	}

	_, _, err = st.Undo(true)
	if err != nil {
		t.Fatal(err)
	}

	got, readErr = os.ReadFile(path) //nolint:gosec // test file
	if readErr != nil || string(got) != "v0\n" {
		t.Fatalf("after forced undo = %q, %v; want v0", got, readErr)
	}
}
