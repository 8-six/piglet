package frontend

import (
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/keys"
)

// quitWindow is how long a second press confirms the first.
const quitWindow = 5 * time.Second

// quitCommand is PiG's command that quits.
const quitCommand = "/quit"

// quitKey holds back the ctrl+c or ctrl+d that could stop background work until it is pressed again.
func (s *session) quitKey(input string, ed fe.Editor) bool {
	key, ok := keys.Parse(input)
	if !ok || key.Release || !key.Char("d") && !key.Char("c") || ed.Text != "" {
		return false
	}

	stops := s.liveWork()
	if stops == "" {
		return false
	}

	if time.Since(s.quitAsked) < quitWindow {
		if key.Char("d") || !s.takesCommands() {
			return false
		}

		s.env.Send(quitCommand) // PiG quits on two ctrl+c in a row, and it saw none

		return true
	}

	s.quitAsked = time.Now()
	s.showLevelToast("ctrl+"+key.Text+" again quits and stops "+stops, fe.ToastWarning)
	_ = s.paint() // a failed repaint is retried by the next one

	return true
}

// asksToQuit reports whether a /quit has to wait for a second enter, because it would stop background work.
func (s *session) asksToQuit(name string) bool {
	stops := s.liveWork()
	if "/"+name != quitCommand || stops == "" || time.Since(s.quitAsked) < quitWindow {
		return false
	}

	s.quitAsked = time.Now()
	s.showLevelToast("enter again quits and stops "+stops, fe.ToastWarning)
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
		parts = append(parts, rowtext.Plural(n, "subagent"))
	}

	return strings.Join(parts, " and ")
}
