package trufflecore

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/truffle-core/internal/git"
	"github.com/8-six/truffle/extensions/truffle-core/internal/stats"
)

// overlayShortcuts are the extra keys that open an overlay.
var overlayShortcuts = map[string]struct { //nolint:gochecknoglobals // shortcut table
	description string
	run         sdk.CommandFunc
}{
	"ctrl+,": {"Open the Truffle settings", settingsCommand},
}

// state is what the live file carries that PiG does not hold itself.
type state struct {
	writeMu     sync.Mutex            // serializes host snapshots
	mu          sync.Mutex            // guards every other field
	quotas      map[string]quotaEntry // by provider, as published
	todos       []todoItem
	prune       json.RawMessage
	agents      json.RawMessage
	tabs        map[string]settingsTab // by id
	git         *git.Status
	stream      stats.StreamLog
	liveChecked time.Time     // when the liveUsage setting was last read
	liveOff     bool          // the liveUsage setting was off at liveChecked
	last        liveFile      // the last file built from PiG's data, which a git change republishes
	kick        chan struct{} // asks the git watcher for a run now
	stopGit     func()
	gitDone     chan struct{} // closed when the git watcher goroutine has returned
	lastBytes   []byte        // the last file body written, without its time
	path        string
	closed      bool // the session ended: a late write must not bring the live file back
	subscribe   sync.Once
}

// write publishes the live file when its content changed since the last write.
func (s *state) write(ctx sdk.Context) {
	s.writeMu.Lock()
	defer s.writeMu.Unlock()

	file, err := ctx.GetSessionFile()
	if err != nil || file == nil {
		return
	}
	// without an agent directory the settings keep their defaults
	agentDir, _ := sdk.AgentDir()

	path := livePath(agentDir, *file)
	if path == "" {
		return
	}

	prompt := readPrompt(ctx)
	models := s.modelFile(ctx)

	var branchSum stats.Totals

	calls := map[string]int{}

	branch, err := ctx.GetBranch()
	if err == nil {
		branchSum, calls = branchTotals(branch)
	}

	r := report{Model: ctx.Model(), Prompt: prompt, Totals: branchSum, Rates: modelRates(ctx), Extra: branchExtra(ctx)}
	r.Window, r.Used, r.Known = contextUsage(ctx)

	contextReport := buildContext(r, branch)

	err = storeItemTexts(itemsDir(path), contextReport)
	if err != nil {
		ctx.Notify(fmt.Sprintf("truffle: context item texts: %v", err), "warning")
	}

	provider := ctx.ModelProvider()

	s.mu.Lock()
	live := liveFile{
		Prune: s.prune, Agents: s.agents,
		SettingsTabs: s.settingsTabs(),
		Quota:        s.quotaRaw(provider),
		Todos:        s.todos, Git: s.git,
		Models: models, Context: contextReport, Tools: toolEntries(prompt, calls),
		Cost: costFileOf(r), SystemPrompt: prompt.text, Commands: extensionCommands(ctx),
	}
	live.Streaming = s.stream.File()
	s.last = live
	err = s.publish(path, live)
	s.mu.Unlock()

	if err != nil {
		ctx.Notify(fmt.Sprintf("truffle: live state: %v", err), "warning")
	}

	s.refreshModels(ctx)
}

// publish writes live to path unless it equals the file last written there. The caller holds mu.
func (s *state) publish(path string, live liveFile) error {
	if s.closed {
		return nil
	}

	body, err := json.Marshal(live)
	if err != nil {
		return fmt.Errorf("encode live state: %w", err)
	}

	if bytes.Equal(body, s.lastBytes) && s.path == path {
		return nil
	}

	live.UpdatedAt = time.Now().UnixNano()

	err = writeLive(path, live)
	if err != nil {
		return err
	}

	s.lastBytes, s.path = body, path

	return nil
}

// quotaRaw is the live file's quota: the current provider's payload, nil when it has none. The caller holds mu.
func (s *state) quotaRaw(provider string) json.RawMessage {
	if q := pickQuota(s.quotas, provider); q != nil {
		return q.Raw()
	}

	return nil
}

// open lets the live file be written again, for a session started after [state.remove].
func (s *state) open() {
	s.mu.Lock()
	defer s.mu.Unlock()

	s.closed = false
}

// remove deletes the live file when the session ends.
func (s *state) remove() {
	s.mu.Lock()
	stop, done := s.stopGit, s.gitDone
	s.stopGit, s.closed = nil, true
	s.mu.Unlock()

	if stop != nil {
		stop()

		if done != nil {
			<-done // the watcher must not rewrite the live file after it is removed
		}
	}

	s.mu.Lock()
	path := s.path                // best-effort cleanup; the file may already be gone
	s.path, s.lastBytes = "", nil // best-effort cleanup; the file may already be gone
	s.mu.Unlock()

	if path != "" {
		_ = os.Remove(path)              // best-effort cleanup; the file may already be gone
		_ = os.RemoveAll(itemsDir(path)) // best-effort cleanup; the directory may already be gone
	}
}
