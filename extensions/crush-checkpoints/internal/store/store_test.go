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

//nolint:cyclop,funlen // fixture writes an old index and checks its load and undo
func TestLoadExistingIndexWithoutTool(t *testing.T) {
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

	err = os.WriteFile(path, []byte("after\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	before, after := sha256.Sum256([]byte("before\n")), sha256.Sum256([]byte("after\n"))
	beforeHash, afterHash := hex.EncodeToString(before[:]), hex.EncodeToString(after[:])

	for h, data := range map[string]string{beforeHash: "before\n", afterHash: "after\n"} {
		err := os.WriteFile(filepath.Join(dir, blobDir, h), []byte(data), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	idx := map[string]any{
		"next": 2,
		"turns": []any{map[string]any{
			"id": 1, "label": "old prompt", "time": time.Now().Format(time.RFC3339),
			"files": []any{map[string]any{
				"path": path, "before": beforeHash, "after": afterHash, "beforeMode": 420, "afterMode": 420,
			}},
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
	if len(sum.Turns) != 1 || len(sum.Turns[0].Files) != 1 || sum.Turns[0].Files[0].Tool != "" {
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

func TestTurnIDAndSkipDeduplication(t *testing.T) {
	st, _ := openTestStore(t)

	id := st.TurnID()
	if id != 1 {
		t.Fatalf("turn id = %d; want 1", id)
	}

	for range 2 {
		err := st.Skip(id, "bash", "bash", "background job not tracked")
		if err != nil {
			t.Fatal(err)
		}
	}

	err := st.Skip(id, "bash", "file.bin", "binary file")
	if err != nil {
		t.Fatal(err)
	}

	sum := st.Summary()
	if len(sum.Turns) != 1 || len(sum.Turns[0].Skipped) != 2 {
		t.Fatalf("skipped = %+v; want 2 entries", sum.Turns)
	}
}

func TestPinnedEmptyTurnSurvivesNewTurn(t *testing.T) {
	st, root := openTestStore(t)
	st.Begin("first")

	first := st.TurnID()
	st.Pin(first)

	st.Begin("second")

	writeTestFile(t, filepath.Join(root, "f.txt"), "v\n")

	err := st.Diff(first, nil, "bash")
	if err != nil {
		t.Fatal(err)
	}

	st.Unpin(first)

	err = st.Skip(first, "bash", "bash", "background job not tracked")
	if err != nil {
		t.Fatal(err)
	}

	sum := st.Summary()
	if len(sum.Turns) != 1 || sum.Turns[0].ID != first || sum.Turns[0].Label != "first" {
		t.Fatalf("turns = %+v; want pinned first turn", sum.Turns)
	}
}

func TestSkipReasons(t *testing.T) {
	cases := []struct {
		err  error
		want string
	}{
		{ErrOutsideWorkspace, "outside the workspace"},
		{ErrTooLarge, "too large to keep"},
		{ErrBinary, "binary file"},
		{ErrUnsupportedFile, "not a regular file"},
		{ErrChanged, "changed while it was read"},
		{ErrBaselineLimit, "baseline limit exceeded"},
	}

	for _, tc := range cases {
		if got := reason(tc.err); got != tc.want {
			t.Errorf("reason(%v) = %q; want %q", tc.err, got, tc.want)
		}
	}
}

func TestCollectRemovesUnreferencedBlobs(t *testing.T) {
	st, _ := openTestStore(t)

	err := st.keep("deadbeef", []byte("x"))
	if err != nil {
		t.Fatal(err)
	}

	if blobCount(t, st) != 1 {
		t.Fatalf("blobs = %d; want 1", blobCount(t, st))
	}

	err = st.Collect()
	if err != nil {
		t.Fatal(err)
	}

	if blobCount(t, st) != 0 {
		t.Fatalf("blobs = %d; want 0 after collect", blobCount(t, st))
	}
}

func TestBaselineOutsideSkipStillKeepsReason(t *testing.T) {
	st, _ := openTestStore(t)
	outside := filepath.Join(t.TempDir(), "outside.txt")

	err := os.WriteFile(outside, []byte("x"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	st.Begin("prompt")

	_, err = st.Before(outside)
	if !errors.Is(err, ErrOutsideWorkspace) {
		t.Fatalf("Before error = %v; want ErrOutsideWorkspace", err)
	}
}
