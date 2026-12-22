package frontend

import (
	"os"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/frontend/chat"
	"github.com/8-six/truffle/frontend/livefile"
	"github.com/8-six/truffle/frontend/settings"
)

const (
	livePoll = 500 * time.Millisecond

	// liveBurstPoll, liveBurstFor and liveSettle cover the gap between the frame that changes the session file and the
	// extension finishing its live file, so a switch and /new show their figures before the next regular poll.
	liveBurstPoll = 10 * time.Millisecond
	liveBurstFor  = time.Second
	liveSettle    = 200 * time.Millisecond
)

// liveState follows the live file truffle-core writes for the session.
type liveState struct {
	sessionFile string
	reader      livefile.Reader
	state       livefile.Live

	cfgReader settings.Reader
	cfg       settings.Settings

	pages settings.PageReader // the files behind the settings pages extensions add

	themeIndex themeIndex
}

// view is the live state as the settings let the box show it.
func (l *liveState) view() livefile.Live {
	live := l.state
	if !l.cfg.ShowGit() {
		live.Git = nil
	}

	if !l.cfg.ShowLiveUsage() {
		live.Streaming = nil
	}

	return live
}

// agentDir is PiG's agent directory, "" when unknown.
func agentDir(getenv func(string) string) string {
	dir, err := sdk.AgentDir()
	if err != nil {
		return getenv("PIG_CODING_AGENT_DIR")
	}

	return dir
}

// settingsPath is the settings file under the agent directory; "" when the directory is unknown.
func (l *liveState) settingsPath(getenv func(string) string) string {
	return settings.Path(agentDir(getenv))
}

// themeEntries are the themes truffle-core's base24 package described, by id.
func (l *liveState) themeEntries(getenv func(string) string) map[string]themeEntry {
	return l.themeIndex.Read(themePath(agentDir(getenv)))
}

// refreshSettings rereads the settings file when it changed and reports whether it did.
func (l *liveState) refreshSettings(getenv func(string) string) bool {
	cfg, changed := l.cfgReader.Read(l.settingsPath(getenv))
	l.cfg = cfg

	return changed
}

// refreshLive rereads the live file now so a viewer opened from a typed command sees the figures it just published.
func (s *session) refreshLive() {
	if s.env.Getenv != nil {
		s.live.refresh(s.env.Getenv)
	}
}

// applySettings pushes the chat's limits from the settings; it reports whether the screen may differ.
func (s *session) applySettings() bool {
	changed := s.live.refreshSettings(s.env.Getenv)
	s.chat.SetLimits(s.live.cfg.ToolRows(), s.live.cfg.ThinkingRows())
	s.chat.SetLook(chat.Look{ImageBlocks: s.live.cfg.ImageChips(), Full: s.live.cfg.Blocks() == settings.BlocksFull})

	return changed
}

// refresh rereads the file when it changed and reports whether it did.
func (l *liveState) refresh(getenv func(string) string) bool {
	path := os.Getenv(livefile.OverrideEnv)

	if path == "" {
		dir, err := sdk.AgentDir()
		if err != nil {
			dir = getenv("PIG_CODING_AGENT_DIR")
		}

		path = livefile.Path(dir, l.sessionFile)
	}

	state, changed := l.reader.Read(path)
	l.state = state

	return changed
}

// wakeLive tells the watcher to poll fast until the new session's live file arrives.
func (s *session) wakeLive() {
	select {
	case s.liveWake <- struct{}{}:
	default:
	}
}

// watchLive polls the live file and repaints when it changed.
func (s *session) watchLive() func() {
	done := make(chan struct{})

	go s.serveLive(done)

	return func() { close(done) }
}

// serveLive runs the live file timer until done, polling fast around a session change and on the regular beat
// otherwise.
func (s *session) serveLive(done <-chan struct{}) {
	timer := time.NewTimer(livePoll)
	defer timer.Stop()

	var fastUntil time.Time

	for {
		select {
		case <-done:
			return
		case <-s.liveWake:
			fastUntil = time.Now().Add(liveBurstFor)

			resetTimer(timer, liveBurstPoll)
		case now := <-timer.C:
			if s.pollLive() && now.Before(fastUntil) {
				fastUntil = now.Add(liveSettle)
			}

			resetTimer(timer, liveWait(fastUntil, now))
		}
	}
}

// pollLive refreshes the live file, settings and animation and repaints when they changed; it reports whether the live
// file changed.
func (s *session) pollLive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	refreshed := s.live.refresh(s.env.Getenv)
	changed := s.applySettings()
	s.syncAnimation()

	if changed || refreshed || s.pruneAging() {
		_ = s.paint() // a failed repaint is retried by the next one
	}

	return refreshed
}

// liveWait is how long the watcher waits after now: the fast interval during a burst, the regular poll otherwise.
func liveWait(fastUntil, now time.Time) time.Duration {
	if now.Before(fastUntil) {
		return liveBurstPoll
	}

	return livePoll
}

// resetTimer re-arms timer for d, draining a pending tick first.
func resetTimer(timer *time.Timer, d time.Duration) {
	if !timer.Stop() {
		select {
		case <-timer.C:
		default:
		}
	}

	timer.Reset(d)
}
