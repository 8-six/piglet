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

func TestRemoveSessionSidecars_RemovesTheLiveFileAndItems(t *testing.T) {
	t.Parallel()

	agent := t.TempDir()
	live := livePath(agent, "/s.jsonl")

	err := os.MkdirAll(itemsDir(live), itemsDirMode)
	if err != nil {
		t.Fatal(err)
	}

	err = os.WriteFile(live, nil, 0o600)
	if err != nil {
		t.Fatal(err)
	}

	err = removeSessionSidecars(agent, "/s.jsonl")
	if err != nil {
		t.Fatal(err)
	}

	for _, path := range []string{live, itemsDir(live)} {
		_, err = os.Stat(path)
		if !errors.Is(err, os.ErrNotExist) {
			t.Errorf("%s is still there: %v", path, err)
		}
	}
}
