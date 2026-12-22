package frontend

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/8-six/truffle/frontend/livefile"
)

func TestLiveState_ReadsTheFileAndHidesByDefault(t *testing.T) {
	s, _ := testSession(t)
	path := filepath.Clean(os.Getenv(livefile.OverrideEnv))

	err := os.WriteFile(path, []byte(`{"updatedAt":1}`), 0o600) //nolint:gosec // the test's own temp file
	if err != nil {
		t.Fatal(err)
	}

	if !s.pollLive() || s.live.state.UpdatedAt != 1 || s.pollLive() {
		t.Errorf("state = %+v", s.live.state)
	}
}

func TestLiveWait_PollsFastDuringABurst(t *testing.T) {
	now := time.Now()

	if liveWait(now.Add(time.Second), now) != liveBurstPoll || liveWait(now, now) != livePoll {
		t.Error("the wait is wrong")
	}

	timer := time.NewTimer(time.Hour)
	defer timer.Stop()

	resetTimer(timer, time.Millisecond)
	<-timer.C

	s := &session{liveWake: make(chan struct{}, 1)}
	s.wakeLive()
	s.wakeLive()

	if len(s.liveWake) != 1 {
		t.Error("waking blocked or did not wake")
	}
}
