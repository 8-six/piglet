package piglincore

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestSessionDeletable_RefusesAnythingButASiblingFile(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()
	current, other := filepath.Join(dir, "now.jsonl"), filepath.Join(dir, "old.jsonl")

	err := os.WriteFile(other, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = sessionDeletable("old", other, current)
	if err != nil {
		t.Errorf("a sibling session: %v", err)
	}

	for path, want := range map[string]error{
		current: errCurrentSession, filepath.Join(dir, "x.txt"): errUnsafeSessionPath,
		"/etc/other.jsonl": errUnsafeSessionPath,
	} {
		err = sessionDeletable("id", path, current)
		if !errors.Is(err, want) {
			t.Errorf("%s: %v, want %v", path, err, want)
		}
	}
}
