package bridge

import (
	"context"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// pigpen addition (docs/local-changes.md): each pi session may run on its own Claude config directory (an account
// profile).

// SetAccountDir sets the Claude config directory of a pi session; "" uses the process's own (CLAUDE_CONFIG_DIR or
// ~/.claude).
func (b *Bridge) SetAccountDir(piSessionID, dir string) {
	if piSessionID == "" {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if b.accountDirs == nil {
		b.accountDirs = map[string]string{}
	}

	if dir == "" {
		delete(b.accountDirs, piSessionID)

		return
	}

	b.accountDirs[piSessionID] = dir
}

// SetPlan replaces the plan the usage events name, for a session on another account.
func (b *Bridge) SetPlan(plan string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.plan = plan
}

// Plan is the plan as configured or detected, "" while unknown.
func (b *Bridge) Plan() string { return b.currentPlan() }

// SwitchAccount moves a pi session to another Claude config directory at once: the session's live Claude Code is
// closed, and the next turn starts Claude Code on the new directory, where the missing transcript makes the sync import
// the session's history. "" is the process's own directory.
func (b *Bridge) SwitchAccount(piSessionID, dir string) {
	b.SetAccountDir(piSessionID, dir)
	b.closeSessionQueries(piSessionID)
}

// OnSessionStart remembers the session's cwd.
func (b *Bridge) OnSessionStart(host Host, reason, previousSessionFile string) {
	defer b.recoverHandler("session_start")

	id := b.hostSessionID(host, "session_start")
	b.rememberSessionCwd(id, host.Cwd())
	b.mu.Lock()
	n := len(b.sessions)
	b.mu.Unlock()
	b.debugf("session_start:%s: retaining %d shared session(s)", reason, n)

	if reason == "fork" && previousSessionFile != "" && id != "" {
		err := b.inheritSessionState(previousSessionFile, id)
		if err != nil {
			b.debugf("session_start:fork: %v", err)
		}
	}
}

// OnSessionBeforeCompact marks the session whose compaction summary runs next.
func (b *Bridge) OnSessionBeforeCompact(host Host) {
	defer b.recoverHandler("session_before_compact")

	b.rememberSummarySession(b.hostSessionID(host, "session_before_compact"))
}

// OnSessionCompactFailed ends the summary operation of a compaction that failed or was aborted: session_compact never
// follows, and the pending summary would hand this session's cwd to a later summary from another session (D7).
func (b *Bridge) OnSessionCompactFailed(host Host) {
	defer b.recoverHandler("session_compact_failed")

	b.forgetSummarySession(b.hostSessionID(host, "session_compact_failed"))
}

// OnSessionBeforeTree marks the session whose branch summary runs next.
func (b *Bridge) OnSessionBeforeTree(host Host) {
	defer b.recoverHandler("session_before_tree")

	b.rememberSummarySession(b.hostSessionID(host, "session_before_tree"))
}

// OnBeforeAgentStart records the rendered prompt and stashes the options it was rendered from.
func (b *Bridge) OnBeforeAgentStart(_ Host, systemPrompt string, options map[string]any) {
	defer b.recoverHandler("before_agent_start")

	parsed := parsePromptOptions(options)

	b.mu.Lock()
	b.lastPromptOptions = parsed
	b.mu.Unlock()
	b.recordSystemPrompt("before_agent_start", systemPrompt, parsed)
}

// OnAgentStart records the fully widened prompt: MCP tool descriptions merge into it only after their servers connect,
// which is after before_agent_start. A subagent embeds that widened prompt verbatim, so it must be a capture key too.
func (b *Bridge) OnAgentStart(host Host) {
	defer b.recoverHandler("agent_start")

	b.recordHostPrompt(host, "agent_start")
}

// OnTurnStart re-keys the prompt at each turn: it fires after the turn's prompt is final, so a mid-run re-render keeps
// exact-match alive.
func (b *Bridge) OnTurnStart(host Host) {
	defer b.recoverHandler("turn_start")

	b.recordHostPrompt(host, "turn_start")
}

// OnSessionCompact and OnSessionTree: pi mutated its messages out from under the bridge.
func (b *Bridge) OnSessionCompact(host Host, tag string) {
	defer b.recoverHandler("session_compact")

	b.historyRewrittenBy(host, tag)
}

// OnSessionTree marks the session's Claude Code history for a rebuild: /tree rewrote PiG's branch.
func (b *Bridge) OnSessionTree(host Host) {
	defer b.recoverHandler("session_tree")

	b.historyRewrittenBy(host, "session_tree")
}

// OnSessionShutdown ends a pi session: its cwd and sync lock go, its parked queries are closed with their progress kept
// for a later resume (a tool that returns terminate: true ends pi's run with Claude Code still parked on its result,
// issue #210), and then every Claude Code child this process started is killed (D10), even when the host fails.
func (b *Bridge) OnSessionShutdown(host Host) {
	defer b.recoverHandler("session_shutdown")
	defer b.killLiveQueries()

	id := b.hostSessionID(host, "session_shutdown")
	b.forgetSessionCwd(id)
	b.mu.Lock()
	delete(b.syncLocks, id)
	b.mu.Unlock()
	b.closeSessionQueries(id)
	b.reportLeaks("session_shutdown")
}

// IsolatedStream serves a one-off query (pi's compaction, branch-summary and AskClaude calls) on its own
// persistSession:false Claude Code process, with no session sync, no MCP server and no touch of the bridge's session
// state.
func (b *Bridge) IsolatedStream(
	ctx context.Context, host Host, model, piContext, options map[string]any, tag string, tools, allowedTools []string,
) (*sdk.ModelEventStream, error) {
	stream := sdk.CreateAssistantMessageEventStream()

	b.queries.Go(func() {
		stream.Push(b.runIsolatedSummary(ctx, host, model, piContext, options, tag, tools, allowedTools))
	})

	return stream, nil
}

// SetFastMode turns Claude Code's fast mode on or off from the next turn on; each turn spawns a fresh Claude Code, so a
// live query keeps the mode it started with.
func (b *Bridge) SetFastMode(on bool) {
	b.fastMode.Store(on)
}

// FastMode reports whether the next turn asks Claude Code for fast mode.
func (b *Bridge) FastMode() bool { return b.fastMode.Load() }
