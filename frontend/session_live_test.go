package frontend

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/sidebar"
)

func TestWatchLiveReadsTheNewSessionsFileBeforeTheNextPoll(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "live.json")

	t.Setenv(sidebar.OverrideEnv, path)
	t.Setenv("PIG_EXT_HOST_INFO", "")

	writeLiveText(t, path, `{"updatedAt":1,"skills":[{"name":"old"}]}`)

	s := newSession(fe.Env{Columns: 120, Getenv: func(string) string { return "" }})
	defer func() {
		_ = s.Close()
	}()

	oldFile := filepath.Join(dir, "old.jsonl")
	frame := fe.Frame{SessionFile: &oldFile}

	err := s.Apply(frame)
	if err != nil {
		t.Fatal(err)
	}

	err = os.Remove(path)
	if err != nil {
		t.Fatal(err)
	}

	newFile := filepath.Join(dir, "new.jsonl")
	frame.SessionFile = &newFile

	err = s.Apply(frame)
	if err != nil {
		t.Fatal(err)
	}

	s.mu.Lock()
	cleared := s.live.state
	s.mu.Unlock()

	if cleared.UpdatedAt != 0 || len(cleared.Skills) != 0 {
		t.Fatalf("after the switch live state = %+v, want the old session's state cleared", cleared)
	}

	writeLiveText(t, path, `{"updatedAt":2,"skills":[{"name":"new"}]}`)
	waitForLiveSkill(t, s, "new")

	writeLiveText(t, path, `{"updatedAt":3,"skills":[{"name":"newer"}]}`)
	waitForLiveSkill(t, s, "newer")
}

// writeLiveText replaces the fixture live file with text.
func writeLiveText(t *testing.T, path, text string) {
	t.Helper()

	err := os.WriteFile(path, []byte(text), 0o600)
	if err != nil {
		t.Fatal(err)
	}
}

// waitForLiveSkill waits up to 200 ms, less than livePoll, for s to read a live file whose only skill is name.
func waitForLiveSkill(t *testing.T, s *session, name string) {
	t.Helper()

	deadline := time.Now().Add(200 * time.Millisecond)

	for {
		s.mu.Lock()
		state := s.live.state
		s.mu.Unlock()

		if len(state.Skills) == 1 && state.Skills[0].Name == name {
			return
		}

		if time.Now().After(deadline) {
			t.Fatalf("live state = %+v after 200ms, want the %q skill before the 500ms poll", state, name)
		}

		time.Sleep(5 * time.Millisecond)
	}
}

func TestAgentDirFallsBackToTheEnvironment(t *testing.T) {
	t.Setenv("PIG_EXT_HOST_INFO", "")

	getenv := func(key string) string {
		if key == "PIG_CODING_AGENT_DIR" {
			return "/agent"
		}

		return ""
	}

	if got := agentDir(getenv); got != "/agent" {
		t.Errorf("agentDir = %q, want the environment's", got)
	}

	var l liveState
	if got := l.settingsPath(getenv); filepath.Dir(filepath.Dir(got)) != "/agent" {
		t.Errorf("settingsPath = %q, want a file under the agent dir", got)
	}

	if got := l.settingsPath(func(string) string { return "" }); got != "" {
		t.Errorf("settingsPath with no agent dir = %q, want none", got)
	}
}

func TestPruneAgingOnlyWithTheContextOverlayOpen(t *testing.T) {
	s := &session{}
	if s.pruneAging() {
		t.Error("cache age moves with the clock while no overlay shows it")
	}
}
