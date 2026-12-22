package frontend

import (
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/agents"
	"github.com/8-six/piglin/frontend/keys"
)

// quitWindow is how long a second ctrl+d confirms the first.
const quitWindow = 5 * time.Second

// quitKey holds back the ctrl+d that would stop background work until it is pressed again.
func (s *session) quitKey(input string, ed fe.Editor) bool {
	key, ok := keys.Parse(input)
	if !ok || key.Release || !key.Char("d") || ed.Text != "" {
		return false
	}

	stops := s.liveWork()
	if stops == "" || time.Since(s.quitAsked) < quitWindow {
		return false
	}

	s.quitAsked = time.Now()
	s.showLevelToast("ctrl+d again quits and stops "+stops, fe.ToastWarning)
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// liveWork counts what ends with PiG, "" for nothing.
func (s *session) liveWork() string {
	var parts []string

	if jobs, _, _ := strings.Cut(bgJobs(s.foot), " · "); jobs != "" {
		parts = append(parts, jobs)
	}

	if n := len(liveRuns(s.live.view())); n > 0 {
		parts = append(parts, agents.Plural(n, "subagent"))
	}

	return strings.Join(parts, " and ")
}
