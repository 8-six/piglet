package frontend

import (
	"os"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/chat"
	"github.com/8-six/pig-crush/frontend/layout"
	"github.com/8-six/pig-crush/frontend/settings"
	"github.com/8-six/pig-crush/frontend/sidebar"
)

const livePoll = 500 * time.Millisecond

// liveState follows the live file the crush extension writes for the session.
type liveState struct {
	sessionFile string
	reader      sidebar.Reader
	state       sidebar.Live

	cfgReader settings.Reader
	cfg       settings.Settings

	pages settings.PageReader // the files behind the settings pages extensions add

	themeIndex themeIndex
}

// view is the live state as the settings let the sidebar and header show it.
func (l *liveState) view() sidebar.Live {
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

// themeEntries are the themes the crush extension's base24 package described, by id.
func (l *liveState) themeEntries(getenv func(string) string) map[string]themeEntry {
	return l.themeIndex.Read(themePath(agentDir(getenv)))
}

// refreshSettings rereads the settings file when it changed and reports whether it did.
func (l *liveState) refreshSettings(getenv func(string) string) bool {
	cfg, changed := l.cfgReader.Read(l.settingsPath(getenv))
	l.cfg = cfg

	return changed
}

// applySettings pushes the chat's limits from the settings; it reports whether the screen may differ.
func (s *session) applySettings() bool {
	changed := s.live.refreshSettings(s.env.Getenv)
	s.chat.SetLimits(s.live.cfg.ToolRows(), s.live.cfg.ThinkingRows())
	s.chat.SetLook(chat.Look{ImageBlocks: s.live.cfg.ImageChips(), Full: s.live.cfg.Blocks() == settings.BlocksFull})

	return changed
}

// refresh rereads the file when it changed and reports whether it did. The agent directory is looked up each time
// because PiG sets the host facts only once its first fused extension connects.
func (l *liveState) refresh(getenv func(string) string) bool {
	path := os.Getenv(sidebar.OverrideEnv)

	if path == "" {
		dir, err := sdk.AgentDir()
		if err != nil {
			dir = getenv("PIG_CODING_AGENT_DIR")
		}

		path = sidebar.Path(dir, l.sessionFile)
	}

	state, changed := l.reader.Read(path)
	l.state = state

	return changed
}

// watchLive polls the live file and repaints when it changed or the sidebar's scrollbar needs to hide.
func (s *session) watchLive() func() {
	done := make(chan struct{})

	go func() {
		ticker := time.NewTicker(livePoll)
		defer ticker.Stop()

		for {
			select {
			case <-done:
				return
			case now := <-ticker.C:
				s.mu.Lock()
				refreshed := s.live.refresh(s.env.Getenv)

				changed := s.applySettings()
				s.syncAnimation()

				if changed || refreshed || s.bar.Animating(now) || s.pruneAging() {
					_ = s.paint() // a failed repaint is retried by the next one
				}
				s.mu.Unlock()
			}
		}
	}()

	return func() { close(done) }
}

// pruneAging reports whether the open Context overlay shows a cache age that moves with the clock.
func (s *session) pruneAging() bool {
	d := s.live.state.Prune

	return s.viewer == viewerContext && d != nil && d.Shown() && d.Cache.LastResponseAt > 0
}

// sidebarRows draws the sidebar pane from the footer and the live file.
func (s *session) sidebarRows(area layout.Rect, foot fe.Footer) []string {
	return s.bar.Render(s.palette, sidebar.Input{
		Footer:  foot,
		Live:    s.live.view(),
		Version: s.env.Version,
		Now:     time.Now(),

		HoverSkill: s.hot.HoverOf(kindSkill), HoverSection: s.hot.HoverOf(kindSection),
		HoverQuota: s.hot.HoverOf(kindQuota) != "", HoverCheckpoints: s.hot.HoverOf(kindCheckpoints) != "",
		HoverAgents: s.hot.HoverOf(kindAgents) != "",
		Dim:         s.live.cfg.Contrast() == settings.ContrastDim, Card: s.live.cfg.Usage() == settings.UsageCard,
	}, area.W, area.H)
}
