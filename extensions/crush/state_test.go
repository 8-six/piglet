package crush

import (
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestConcurrentLiveWritersKeepLatestSnapshot(t *testing.T) {
	var s state

	path := filepath.Join(t.TempDir(), "live.json")

	const writers = 20

	var wg sync.WaitGroup

	for range writers {
		wg.Go(func() {
			s.mu.Lock()
			defer s.mu.Unlock()

			s.last.Todos = append(s.last.Todos, todoItem{Content: "entry"})

			err := s.publish(path, s.last)
			if err != nil {
				t.Errorf("publish: %v", err)
			}
		})
	}

	wg.Wait()

	data, err := os.ReadFile(path) //nolint:gosec // path is in the test directory
	if err != nil {
		t.Fatal(err)
	}

	var got liveFile

	err = json.Unmarshal(data, &got)
	if err != nil {
		t.Fatal(err)
	}

	if len(got.Todos) != writers {
		t.Errorf("got %d entries, want %d", len(got.Todos), writers)
	}
}

func TestFailedLiveWriteCanBeRetried(t *testing.T) {
	var s state

	dir := t.TempDir()
	path := filepath.Join(dir, "file", "live.json")

	err := os.WriteFile(filepath.Join(dir, "file"), []byte("x"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	live := liveFile{Todos: []todoItem{{Content: "test"}}}

	s.mu.Lock()
	err = s.publish(path, live)
	s.mu.Unlock()

	if err == nil {
		t.Fatal("expected failed write")
	}

	err = os.Remove(filepath.Join(dir, "file"))
	if err != nil {
		t.Fatal(err)
	}

	s.mu.Lock()
	err = s.publish(path, live)
	s.mu.Unlock()

	if err != nil {
		t.Fatal(err)
	}

	_, err = os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
}
