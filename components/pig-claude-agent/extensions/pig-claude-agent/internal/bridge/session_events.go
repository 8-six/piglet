package bridge

import (
	"context"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/config"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/modelpolicy"
)

// Each session may use its own Claude config directory.

// SetAccountDir sets the session's Claude config directory; "" uses the process's.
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

// SetLogin applies the provider settings of a login found after New: the plan and the models it opens.
func (b *Bridge) SetLogin(p *config.ProviderConfig) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.longContext = LongContextSettings(p)
	if p.Plan != nil {
		b.plan, b.pendingNotices = *p.Plan, nil // the notices ask for the plan
	}
}

// longContextSettings is what decides the 1M context models.
func (b *Bridge) longContextSettings() modelpolicy.LongContextSettings {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.longContext
}

// Plan is the plan as configured or detected, "" while unknown.
func (b *Bridge) Plan() string { return b.currentPlan() }

// SwitchAccount moves a session to another config directory now. The next turn imports its history there.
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

// OnSessionCompactFailed drops the pending summary, so another session does not get this cwd.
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

// OnAgentStart records the final prompt: MCP descriptions merge in only after before_agent_start.
func (b *Bridge) OnAgentStart(host Host) {
	defer b.recoverHandler("agent_start")

	b.recordHostPrompt(host, "agent_start")
}

// OnTurnStart re-keys the prompt, which may re-render mid-run.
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

// OnSessionShutdown closes parked queries, keeping their progress (issue #210), and kills every child.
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

// IsolatedStream runs a one-off query (compaction, branch summary) without session or MCP.
func (b *Bridge) IsolatedStream(
	ctx context.Context, host Host, model, piContext, options map[string]any, tag string, tools, allowedTools []string,
) (*sdk.ModelEventStream, error) {
	stream := sdk.CreateAssistantMessageEventStream()

	b.queries.Go(func() {
		stream.Push(b.runIsolatedSummary(ctx, host, model, piContext, options, tag, tools, allowedTools))
	})

	return stream, nil
}

// SetFastMode applies from the next turn.
func (b *Bridge) SetFastMode(on bool) {
	b.fastMode.Store(on)
}

// FastMode reports whether the next turn asks Claude Code for fast mode.
func (b *Bridge) FastMode() bool { return b.fastMode.Load() }
