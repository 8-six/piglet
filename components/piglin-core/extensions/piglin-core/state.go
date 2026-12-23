package piglincore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/livestate"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/piglin-core/internal/git"
	"github.com/8-six/piglin/extensions/piglin-core/internal/stats"
)

// overlayShortcuts are the extra keys that open an overlay.
var overlayShortcuts = map[string]struct { //nolint:gochecknoglobals // shortcut table
	description string
	run         sdk.CommandFunc
}{
	"ctrl+,": {"Open the Piglin settings", settingsCommand},
}

// state is what the live state carries that PiG does not hold itself.
type state struct {
	writeMu     sync.Mutex // serializes host snapshots and guards extra
	extra       extraLog
	timer       *time.Timer           // runs the queued write
	queued      *sdk.Context          // the context of the newest event not yet written
	mu          sync.Mutex            // guards every other field
	quotas      map[string]quotaEntry // by provider, as published
	todos       []todoItem
	prune       json.RawMessage
	agents      json.RawMessage
	jobs        json.RawMessage
	tabs        map[string]settingsTab // by id
	git         *git.Status
	stream      stats.StreamLog
	liveChecked time.Time     // when the liveUsage setting was last read
	liveOff     bool          // the liveUsage setting was off at liveChecked
	last        liveState     // the parts read from PiG by the last write, which republish completes
	provider    string        // the model's provider at the last write
	kick        chan struct{} // asks the git watcher for a run now
	stopGit     func()
	gitDone     chan struct{} // closed when the git watcher goroutine has returned
	lastBytes   []byte        // the last body published
	session     string        // the session file of lastBytes, "" before the first write
	closed      bool          // the session ended: a late write must not bring its state back
	subscribe   sync.Once
}

// write publishes the live state when its content changed since the last write.
func (s *state) write(ctx sdk.Context) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	if s.isClosed() || !livestate.Followed() {
		return
	}

	file, err := ctx.GetSessionFile()
	if err != nil || file == nil {
		return
	}
	// without an agent directory the settings keep their defaults
	agentDir, _ := sdk.AgentDir()

	prompt := readPrompt(ctx)
	models := s.modelFile(ctx)

	r := report{Model: ctx.Model(), Prompt: prompt, Calls: map[string]int{}, Rates: modelRates(ctx)}

	branch, err := ctx.GetBranch()
	if err == nil {
		r.Totals, r.Calls = branchTotals(branch)
		r.Extra = s.extra.read(ctx, branch)
	}

	r.Window, r.Used, r.Known = contextUsage(ctx)

	contextReport := buildContext(r, branch)

	err = storeItemTexts(itemsDir(livePath(agentDir, *file)), contextReport)
	if err != nil {
		ctx.Notify(fmt.Sprintf("piglin: context item texts: %v", err), "warning")
	}

	live := liveState{
		Models: models, Context: contextReport, Tools: toolEntries(prompt, r.Calls),
		Cost: costFileOf(r), SystemPrompt: prompt.text, Commands: extensionCommands(ctx),
	}
	provider := ctx.ModelProvider()

	s.mu.Lock()
	s.last, s.provider = live, provider
	err = s.republish(*file)
	s.mu.Unlock()

	if err != nil {
		ctx.Notify(fmt.Sprintf("piglin: live state: %v", err), "warning")
	}

	s.serveModels(ctx)
}

// republish publishes the parts of the last write with the current reports, git status and stream. An empty session is
// one not written yet, whose first write has them. The caller holds mu.
func (s *state) republish(session string) error {
	if session == "" {
		return nil
	}

	live := s.last
	live.Prune, live.Agents, live.Jobs = s.prune, s.agents, s.jobs
	live.SettingsTabs, live.Quota = s.settingsTabs(), s.quotaRaw(s.provider)
	live.Todos, live.Git, live.Streaming = s.todos, s.git, s.stream.File()

	return s.publish(session, live)
}

// writeDelay gathers the events of a turn into one write.
const writeDelay = 200 * time.Millisecond

// writeSoon publishes the live state after writeDelay, off the event handler: building it reads the whole branch, and
// PiG waits for the handler.
func (s *state) writeSoon(ctx sdk.Context) {
	s.mu.Lock()
	defer s.mu.Unlock()

	if s.closed {
		return
	}

	s.queued = &ctx
	if s.timer == nil {
		s.timer = time.AfterFunc(writeDelay, s.flush)
	}
}

// flush writes the queued event's state.
func (s *state) flush() {
	s.mu.Lock()
	ctx := s.queued
	s.queued, s.timer = nil, nil
	s.mu.Unlock()

	if ctx != nil {
		s.write(*ctx)
	}
}

func (s *state) isClosed() bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	return s.closed
}

// publish hands live to the frontend unless it equals the last one of the session. The caller holds mu.
func (s *state) publish(session string, live liveState) error {
	if s.closed {
		return nil
	}

	body, err := json.Marshal(live)
	if err != nil {
		return fmt.Errorf("encode live state: %w", err)
	}

	if bytes.Equal(body, s.lastBytes) && s.session == session {
		return nil
	}

	livestate.Publish(session, body)

	s.lastBytes, s.session = body, session

	return nil
}

// quotaRaw is the live state's quota: the current provider's payload, nil when it has none. The caller holds mu.
func (s *state) quotaRaw(provider string) json.RawMessage {
	if q := pickQuota(s.quotas, provider); q != nil {
		return q.Raw()
	}

	return nil
}

// open lets the live state be published again, for a session started after [state.remove].
func (s *state) open() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = false
}

// remove drops the live state when the session ends.
func (s *state) remove() {
	s.mu.Lock()
	stop, done := s.stopGit, s.gitDone
	s.stopGit, s.closed = nil, true

	if s.timer != nil {
		s.timer.Stop()
		s.timer, s.queued = nil, nil
	}
	s.mu.Unlock()

	// A write under way must finish before its files are removed.
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	if stop != nil {
		stop()

		if done != nil {
			<-done // the watcher must not publish the state after it is dropped
		}
	}

	s.mu.Lock()
	session := s.session
	s.session, s.lastBytes = "", nil
	s.mu.Unlock()

	if session != "" {
		livestate.Drop(session)

		agentDir, _ := sdk.AgentDir()
		_ = os.RemoveAll(itemsDir(livePath(agentDir, session))) // best effort: the directory may already be gone
	}
}
