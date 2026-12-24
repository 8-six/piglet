package frontend

import (
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/frontend/chat"
	"github.com/8-six/piglin/frontend/corestate"
	"github.com/8-six/piglin/frontend/settings"
)

const (
	livePoll  = 500 * time.Millisecond // settings, the clocks on the screen
	liveFrame = 100 * time.Millisecond // the least time between two reads
)

// liveState follows what piglin-core publishes for the session.
type liveState struct {
	sessionFile string
	reader      corestate.Reader
	state       corestate.Live

	cfgReader settings.Reader
	cfg       settings.Settings

	pages settings.PageReader // the files behind the settings pages extensions add
}

// view is the live state as the settings let the box show it.
func (l *liveState) view() corestate.Live {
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

// refreshSettings rereads the settings file when it changed and reports whether it did.
func (l *liveState) refreshSettings(getenv func(string) string) bool {
	cfg, changed := l.cfgReader.Read(l.settingsPath(getenv))
	l.cfg = cfg

	return changed
}

// refreshLive reads the state now so a viewer opened from a typed command sees the figures it just published.
func (s *session) refreshLive() { s.live.refresh() }

// applySettings pushes the chat's limits from the settings; it reports whether the screen may differ.
func (s *session) applySettings() bool {
	changed := s.live.refreshSettings(s.env.Getenv)
	s.chat.SetLimits(s.live.cfg.ToolRows(), s.live.cfg.ThinkingRows())
	icon.Use(s.live.cfg.IconSet())
	s.chat.SetLook(chat.Look{
		ImageBlocks: s.live.cfg.ImageChips(), Full: s.live.cfg.Blocks() == settings.BlocksFull, Icons: icon.Set(),
	})
	s.recolor()

	return changed
}

// refresh reads the session's state and reports whether it changed.
func (l *liveState) refresh() bool {
	state, changed := l.reader.Read(l.sessionFile)
	l.state = state

	return changed
}

// wakeLive tells the watcher that a state was published. It never blocks; see [corestate.Follow].
func (s *session) wakeLive() {
	select {
	case s.liveWake <- struct{}{}:
	default:
	}
}

// watchLive repaints when the state, the settings or a clock on the screen changed.
func (s *session) watchLive() func() {
	done := make(chan struct{})

	go s.serveLive(done)

	return func() { close(done) }
}

// serveLive reads after each wake, at most once per liveFrame, and every livePoll, until done.
func (s *session) serveLive(done <-chan struct{}) {
	timer := time.NewTimer(livePoll)
	defer timer.Stop()

	var readAt time.Time

	for {
		select {
		case <-done:
			return
		case <-s.liveWake:
			timer.Reset(liveWait(readAt, time.Now()))
		case readAt = <-timer.C:
			s.pollLive()
			timer.Reset(livePoll)
		}
	}
}

// pollLive rereads the state, the settings and the animation; it reports a change of the state.
func (s *session) pollLive() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	focus := s.focusedModel()

	refreshed := s.live.refresh()
	if refreshed {
		s.modelsRead(focus)
	}

	changed := s.applySettings()
	s.syncAnimation()

	if changed || refreshed || s.pruneAging() || s.workOpen && s.stopCommand() != "" { // its time and output go on
		_ = s.paint() // a failed repaint is retried by the next one
	}

	return refreshed
}

// liveWait is how long a wake at now waits for the frame of the read at readAt to end.
func liveWait(readAt, now time.Time) time.Duration {
	return max(readAt.Add(liveFrame).Sub(now), 0)
}
