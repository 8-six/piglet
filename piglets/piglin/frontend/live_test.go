package frontend

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/livestate"

	"github.com/8-six/piglin/frontend/livefile"
)

func TestLiveState_ReadsTheFileAndHidesByDefault(t *testing.T) {
	s, _ := testSession(t)
	path := filepath.Clean(os.Getenv(livefile.FixtureEnv))

	err := os.WriteFile(path, []byte(`{"updatedAt":1}`), 0o600) //nolint:gosec // the test's own temp file
	if err != nil {
		t.Fatal(err)
	}

	if !s.pollLive() || s.live.state.UpdatedAt != 1 || s.pollLive() {
		t.Errorf("state = %+v", s.live.state)
	}
}

func TestServeLive_ReadsAfterAPublish(t *testing.T) {
	s, _ := testSession(t)
	t.Setenv(livefile.FixtureEnv, "")

	s.live.sessionFile = t.Name()

	livefile.Follow(s.wakeLive)
	defer livestate.Follow(nil)

	stop := s.watchLive()
	defer stop()

	livestate.Publish(t.Name(), []byte(`{"systemPrompt":"now"}`))

	deadline := time.Now().Add(livePoll / 2) // the poll must not be what found it

	for time.Now().Before(deadline) {
		s.mu.Lock()
		got := s.live.state.SystemPrompt
		s.mu.Unlock()

		if got == "now" {
			return
		}

		time.Sleep(time.Millisecond)
	}

	t.Error("the published state was not read before the next poll")
}

func TestLiveWait_ReadsOncePerFrame(t *testing.T) {
	now := time.Now()

	if got := liveWait(now, now.Add(time.Hour)); got != 0 {
		t.Errorf("after a quiet time the wait is %v", got)
	}

	if got := liveWait(now, now.Add(liveFrame/4)); got != liveFrame*3/4 {
		t.Errorf("inside a frame the wait is %v", got)
	}
}

func TestWakeLive_NeverBlocks(t *testing.T) {
	s := &session{liveWake: make(chan struct{}, 1)}
	s.wakeLive()
	s.wakeLive()

	if len(s.liveWake) != 1 {
		t.Error("waking did not wake once")
	}
}

// writeLive replaces the session's live file.
func writeLive(tb testing.TB, text string) {
	tb.Helper()

	path := filepath.Clean(os.Getenv(livefile.FixtureEnv))

	err := os.WriteFile(path, []byte(text), 0o600) //nolint:gosec // the test's own temp file
	if err != nil {
		tb.Fatal(err)
	}
}
