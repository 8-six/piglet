package bridge

import (
	"context"
	"maps"
	"runtime/debug"
	"slices"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/promptcapture"
)

// Event entry points the extension forwards from PiG (index.ts default export). Each takes the per-call host and never
// lets a panic reach it.

// promptOptions are the pi prompt options stashed at before_agent_start. They are pi config, stable across a turn; only
// the auto-generated tool list in the rendered prompt varies, so the later boundaries reuse them.
type promptOptions struct {
	input promptcapture.Input
	// selectedTools is nil when the options named none (every tool counts as selected).
	selectedTools []string
	hasSelected   bool
}

// parsePromptOptions reads systemPromptOptions. Sections arrive ordered
// ([]promptcapture.Section) or as a map, which is taken in name order.
func parsePromptOptions(options map[string]any) *promptOptions {
	if options == nil {
		return nil
	}

	p := &promptOptions{
		input: promptcapture.Input{Custom: str(options["customPrompt"]), Append: str(options["appendSystemPrompt"])},
	}
	p.input.ContextFiles = parseContextFiles(options["contextFiles"])
	p.input.Skills = parseSkills(options["skills"])
	p.input.Sections = parseSections(options["sections"])
	p.selectedTools, p.hasSelected = parseSelectedTools(options["selectedTools"])

	return p
}

func parseContextFiles(value any) []promptcapture.ContextFile {
	switch files := value.(type) {
	case []promptcapture.ContextFile:
		return files
	case []any:
		var out []promptcapture.ContextFile

		for _, raw := range files {
			f := obj(raw)
			out = append(out, promptcapture.ContextFile{Path: str(f[keyPath]), Content: str(f[keyContent])})
		}

		return out
	default:
		return nil
	}
}

func parseSkills(value any) []map[string]any {
	switch skills := value.(type) {
	case []map[string]any:
		return skills
	case []any:
		var out []map[string]any

		for _, raw := range skills {
			if s := obj(raw); s != nil {
				out = append(out, s)
			}
		}

		return out
	default:
		return nil
	}
}

func parseSections(value any) []promptcapture.Section {
	switch sections := value.(type) {
	case []promptcapture.Section:
		return sections
	case map[string]string:
		var out []promptcapture.Section

		for _, name := range slices.Sorted(maps.Keys(sections)) {
			out = append(out, promptcapture.Section{Name: name, Text: sections[name]})
		}

		return out
	case map[string]any:
		var out []promptcapture.Section

		for _, name := range sortedKeys(sections) {
			out = append(out, promptcapture.Section{Name: name, Text: str(sections[name])})
		}

		return out
	default:
		return nil
	}
}

// parseSelectedTools returns the selected tool names and whether the options named any list at all.
func parseSelectedTools(value any) (tools []string, named bool) {
	switch selected := value.(type) {
	case []string:
		return selected, true
	case []any:
		for _, t := range selected {
			tools = append(tools, str(t))
		}

		return tools, true
	default:
		return nil, false
	}
}

// recordSystemPrompt keys the prompt pi rendered, with the stashed options, at one capture boundary.
func (b *Bridge) recordSystemPrompt(source, systemPrompt string, options *promptOptions) {
	if systemPrompt == "" {
		return
	}

	var in promptcapture.Input
	if options != nil {
		in = options.input
		// Skills are read through the read tool; with it deselected there is no way to load them.
		if options.hasSelected && !slices.Contains(options.selectedTools, "read") {
			in.Skills = nil
		}
	}

	b.captures.Record(systemPrompt, in, source)
}

func (b *Bridge) stashedPromptOptions() *promptOptions {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.lastPromptOptions
}

// recoverHandler contains a panic from an event handler: it becomes a debug line.
func (b *Bridge) recoverHandler(name string) {
	//nolint:revive // the shape follows the reference
	if r := recover(); r != nil {
		b.debugf("%s: recovered from panic: %v\n%s", name, r, debug.Stack())
	}
}

// hostSessionID is the pi session the host serves, "" when it cannot say.
func (b *Bridge) hostSessionID(host Host, event string) string {
	id, err := host.SessionID()
	if err != nil {
		b.debugf("%s: cannot read the session id: %v", event, err)
	}

	return id
}

// OnSessionStart remembers the session's cwd. Mirrors stay: each is keyed by its own pi session id, so switching
// sessions erases none of them. A fork or clone starts from its parent's mirror, so its first turn forks the parent's
// Claude Code session.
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

// OnBeforeAgentStart records the rendered prompt and stashes the options it was rendered from. systemPromptOptions
// carries custom, append, contextFiles, skills, sections and selectedTools.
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
// exact-match alive. The stashed options can lag a mid-run tool-loadout change; a stale skills list beats failing the
// turn.
func (b *Bridge) OnTurnStart(host Host) {
	defer b.recoverHandler("turn_start")

	b.recordHostPrompt(host, "turn_start")
}

func (b *Bridge) recordHostPrompt(host Host, source string) {
	prompt, err := host.SystemPrompt()
	if err != nil {
		b.debugf("%s: cannot read the system prompt: %v", source, err)

		return
	}

	b.recordSystemPrompt(source, prompt, b.stashedPromptOptions())
}

// OnSessionCompact and OnSessionTree: pi mutated its messages out from under the bridge. The next sync must REBUILD
// rather than REUSE, and a query parked at a tool boundary is discarded when its tool result arrives (the mark arms
// it). The rewrite belongs to the compacting session; others stay untouched. tag is the debug-log prefix,
// session_compact:<reason>:willRetry=<bool> as the event reports it.
func (b *Bridge) OnSessionCompact(host Host, tag string) {
	defer b.recoverHandler("session_compact")

	b.historyRewrittenBy(host, tag)
}

// OnSessionTree marks the session's Claude Code history for a rebuild: /tree rewrote PiG's branch.
func (b *Bridge) OnSessionTree(host Host) {
	defer b.recoverHandler("session_tree")

	b.historyRewrittenBy(host, "session_tree")
}

func (b *Bridge) historyRewrittenBy(host Host, event string) {
	id := b.hostSessionID(host, event)
	b.markRebuildForSession(id, event)
	b.forgetSummarySession(id)
}

// OnSessionShutdown ends a pi session: its cwd and sync lock go, its parked queries are closed with their progress kept
// for a later resume (a tool that returns terminate: true ends pi's run with Claude Code still parked on its result,
// issue #210), and then every Claude Code child this process started is killed (D10), even when the host fails. Mirrors
// stay; they are keyed per pi session and persisted.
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

// closeSessionQueries closes every query the shutting-down pi session still holds.
func (b *Bridge) closeSessionQueries(piSessionID string) {
	for _, q := range b.liveContexts() {
		if q.piSessionID != piSessionID {
			continue
		}

		q.mu.Lock()
		active, pending, ps := q.activeQuery != nil, len(q.pendingToolCalls), q.promptStream != nil
		q.mu.Unlock()

		if active {
			b.debugf("session_shutdown: closing parked query — pendingToolCalls=%d promptStream=%t", pending, ps)
		} else {
			b.debugf("WARNING: session_shutdown left a context with no query — pendingToolCalls=%d promptStream=%t", pending, ps)
		}

		b.discardRewrittenQuery(context.Background(), q, "Session shut down; this query was closed.")
	}
}

// killLiveQueries aborts every live query, then kills every Claude Code child still running (the SDK's killAll): one
// parked at a tool call does not exit when its stdin ends and keeps calling the API.
func (b *Bridge) killLiveQueries() {
	for _, q := range b.liveContexts() {
		q.mu.Lock()
		abort := q.abort
		q.mu.Unlock()

		if abort != nil {
			abort()
		}
	}

	ccproto.ShutdownOwner(b)
}
