package frontend

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestOpenAllSessions_ListsEveryFolder(t *testing.T) {
	s, _ := testSession(t)
	root := t.TempDir()

	for _, name := range []string{"a", "b"} {
		dir := filepath.Join(root, "--"+name+"--")
		line := `{"type":"session","id":"` + name + `","cwd":"/w/` + name + `","timestamp":"2026-01-01T00:00:00Z"}`

		err := os.Mkdir(dir, 0o700)
		if err == nil {
			err = os.WriteFile(filepath.Join(dir, "s.jsonl"), []byte(line+"\n"), 0o600)
		}

		if err != nil {
			t.Fatal(err)
		}
	}

	s.live.sessionFile = filepath.Join(root, "--a--", "s.jsonl")

	s.mu.Lock()
	s.openAllSessions()
	s.mu.Unlock()

	for deadline := time.Now().Add(5 * time.Second); ; time.Sleep(time.Millisecond) {
		s.mu.Lock()
		loading := s.sessions.loading
		s.mu.Unlock()

		if !loading {
			break
		}

		if time.Now().After(deadline) {
			t.Fatal("the sessions were not read")
		}
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	if got := s.sessionEntries(); len(got) != 3 || got[1].info[:1] == got[2].info[:1] || s.pickedSession() != "a" {
		t.Errorf("entries = %+v, picked %q", got, s.pickedSession())
	}

	s.sessionsInput("\t")

	if got := s.sessionEntries(); len(got) != 2 || s.sessions.scope != scopeFolder {
		t.Errorf("tab shows %+v", got)
	}
}
