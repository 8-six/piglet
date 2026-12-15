package bridge

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os/exec"
	"runtime/debug"
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/trace"
)

// claudeMdExcludes keeps Claude Code from loading instruction files pi already forwards.
//
//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var claudeMdExcludes = []string{"**/CLAUDE.md", "**/AGENTS.md", "**/.claude/rules/**"}

// The prompts a continuation query opens with: the pi turn goes on, but its last message is a tool result rather than a
// prompt, and Claude Code cannot resume a session without one.
const (
	continueAfterRewritePrompt = "[Your context was compacted. What precedes this is a summary plus the most recent " +
		"messages, " +
		"ending with the tool result you were waiting for. Continue the task from there.]"
	continueAfterResumePrompt = "[Your session was interrupted and resumed. What precedes this ends with the tool " +
		"result " +
		"you were waiting for. Continue the task from there.]"
	discardedQueryReason = "Context changed; this query was discarded."
)

// errorStream is a stream that fails its turn with message. The provider contract reports a failed turn on the stream,
// so any caller sees it, not only pi's agent loop.
func errorStream(model map[string]any, message string) *sdk.ModelEventStream {
	stream := sdk.CreateAssistantMessageEventStream()
	stream.Push(
		map[string]any{keyType: kindError, keyReason: kindError, kindError: newAssistantOutput(model, "", kindError,
			message)},
	)

	return stream
}

// abortedStream is a stream that ends its turn as aborted.
func abortedStream(model map[string]any) *sdk.ModelEventStream {
	stream := sdk.CreateAssistantMessageEventStream()
	stream.Push(
		map[string]any{
			keyType: kindError, keyReason: stopAborted, kindError: newAssistantOutput(model, "", stopAborted,
				"Operation aborted"),
		},
	)

	return stream
}

// StreamSimple is the provider entry point. PiG calls it for each new prompt and each tool result: either the result is
// delivered to the parked query that owns it, or a fresh query starts. ctx is the call's cancellation (pi's abort
// signal). A panic in bridge code becomes an error event, never an escape into the host.
func (b *Bridge) StreamSimple(
	ctx context.Context, host Host, model, piContext, options map[string]any,
) (stream *sdk.ModelEventStream, err error) {
	defer func() {
		if r := recover(); r != nil {
			b.debugf("provider: recovered from panic: %v\n%s", r, debug.Stack())
			stream, err = errorStream(model, fmt.Sprintf("claude bridge internal error: %v", r)), nil
		}
	}()

	return b.streamSimple(ctx, host, model, piContext, options), nil
}

// messagesOf is the context's messages, whichever slice type the host decoded them to.
func messagesOf(piContext map[string]any) []map[string]any {
	switch m := piContext["messages"].(type) {
	case []map[string]any:
		return m
	case []any:
		out := make([]map[string]any, 0, len(m))
		for _, raw := range m {
			if msg := obj(raw); msg != nil {
				out = append(out, msg)
			}
		}

		return out
	}

	return nil
}

// nonSystem is the conversation without pi's system messages.
func nonSystem(messages []map[string]any) []map[string]any {
	all := make([]any, len(messages))
	for i, m := range messages {
		all[i] = m
	}

	return convert.NonSystemMessages(all)
}

// streamCall is one provider call: its stream and the pi values it carries. The call's context travels as a parameter.
type streamCall struct {
	host        Host
	stream      *sdk.ModelEventStream
	model       map[string]any
	piContext   map[string]any
	messages    []map[string]any
	options     map[string]any
	piSessionID string
}

// lastRole is the role of the call's last message, "" for none.
func (c *streamCall) lastRole() string {
	if len(c.messages) == 0 {
		return ""
	}

	return str(c.messages[len(c.messages)-1]["role"])
}

//nolint:cyclop,funlen,gocognit,revive // port of the reference; its control flow and names stay comparable
func (b *Bridge) streamSimple(
	ctx context.Context, host Host, model, piContext, options map[string]any,
) *sdk.ModelEventStream {
	b.showStartupNoticeOnce(host)
	// PiG hands providers a transcript (prompt and tools folded into system
	// messages): fold it back out to the prompt and tools fields every sync and prompt-capture lookup below assumes.
	piContext = convert.ToBridgeContext(piContext)
	messages := messagesOf(piContext)

	// Compaction, branch-summary and bug-report calls use cacheRetention "none". Their prompts bypass the capture
	// boundaries, so they go to an isolated process with no session sync.
	if str(options["cacheRetention"]) == valueNone {
		b.debugf("provider: one-off summarizer call (cacheRetention none) routed to isolated summary, msgs=%d", len(messages))
		// IsolatedStream never errs: a failure is the stream's error event.
		isolated, _ := b.IsolatedStream(ctx, host, model, piContext, options, "compact-summary", nil, nil)

		return isolated
	}

	call := &streamCall{
		host: host, stream: sdk.CreateAssistantMessageEventStream(), model: model, piContext: piContext,
		messages: messages, options: options, piSessionID: str(options["sessionId"]),
	}
	if trace.Enabled() {
		trace.Event(
			keyInput,
			map[string]any{"piSession": call.piSessionID, keyModel: str(model["id"]), "messages": trace.Messages(messages)},
		)
	}

	activeQuery := b.hasActiveQuery()
	b.debugf("provider: streamSimple called, activeQuery=%t, lastMsgRole=%s", activeQuery, call.lastRole())

	parked := b.findParkedQuery(ctx, call)
	if parked.failure != nil {
		return parked.failure
	}

	if parked.rewritten {
		// Recomputed, not cleared: a reentrant subagent may still hold a query of its own.
		activeQuery = b.hasActiveQuery()
	}

	if activeQuery && call.lastRole() == kindUser && len(parked.results) == 0 {
		b.debugf("provider: active query user-only call treated as reentrant fresh query, ctx.msgs=%d", len(messages))
	}

	if parked.query != nil {
		return b.deliverToParked(ctx, call, parked)
	}

	// --- Orphaned tool result (e.g. the user aborted a tool call) ---
	// The query is gone but pi still delivered the result: end the turn so pi waits for the next real user message.
	// Only when this call's own context is cancelled: a result that arrives otherwise (after a restart, a crash, a
	// stall, an overflow or quota retry) has no parked query either and falls through to the fresh-query path, which
	// resumes the Claude Code session and delivers it.
	unparkedToolResult := call.lastRole() == kindToolResult && !parked.rewritten
	if unparkedToolResult && ctx.Err() != nil {
		b.debugf("provider: orphaned tool result after abort, emitting end_turn")
		// No query owns this result, so there is no context to reset: a throwaway supplies the empty message this turn
		// ends with.
		c := newQueryContext()
		c.resetTurnState(model)
		call.stream.Push(map[string]any{keyType: eventDone, keyReason: stopStop, keyMessage: c.turnOutput})

		return call.stream
	}

	// A fresh request replaces a parked query of this same pi session. Its
	// synchronous progress commit happens before sync takes a state identity.
	if call.piSessionID != "" {
		for _, other := range b.liveContexts() {
			if other.piSessionID == call.piSessionID {
				b.discardRewrittenQuery(ctx, other, discardedQueryReason)
			}
		}
	}

	return b.freshQuery(ctx, call, unparkedToolResult, parked.rewritten)
}

// parkedCall is what a call's tool results say about the queries parked at a tool boundary.
type parkedCall struct {
	// query is the parked query the results answer, nil when none.
	query   *QueryContext
	results []convert.McpResult
	// rewritten: a parked query was discarded because pi rewrote its history under it.
	rewritten bool
	// failure is the stream to return when the history could not be checked.
	failure *sdk.ModelEventStream
}

// findParkedQuery finds the parked query this call's tool results answer. A query whose conversation pi rewrote while
// it sat parked is discarded, so the tool result carries the turn into a fresh query over the rewritten history.
func (b *Bridge) findParkedQuery(ctx context.Context, call *streamCall) parkedCall {
	var parked parkedCall

	if len(b.liveContexts()) > 0 {
		parked.results, _ = convert.ExtractAllToolResults(call.messages)
		if len(parked.results) > 0 {
			parked.query = b.contextForToolResults(parked.results, call.piSessionID)
		}
	}

	// The staleness mark is per pi session: a subagent's compaction must not discard the parent's parked query, and
	// vice versa. Extensions can also edit the selected history without a rewrite event; compare the live prefix before
	// feeding this query a result.
	if parked.query == nil {
		return parked
	}

	reason, err := b.divergenceReason(parked.query, call.messages)
	if err != nil {
		// A history that can't be checked can't continue the query either.
		b.discardRewrittenQuery(ctx, parked.query, discardedQueryReason)

		parked.failure = errorStream(call.model, err.Error())

		return parked
	}

	if reason != "" {
		b.debugf("provider: discarding parked query: %s", reason)
		b.discardRewrittenQuery(ctx, parked.query, discardedQueryReason)

		parked.query = nil
		parked.rewritten = true
	}

	return parked
}

// divergenceReason says why a parked query no longer matches pi's history, "" when it still does.
func (b *Bridge) divergenceReason(q *QueryContext, messages []map[string]any) (string, error) {
	if b.contextStale(q) {
		return "rewrite-event", nil
	}

	div, err := q.recording.Divergence(nonSystem(messages))
	if err != nil {
		return "", err
	}

	switch {
	case div.Duplicate:
		return "history-diverged at a duplicate record", nil
	case div.Diverged:
		return fmt.Sprintf("history-diverged at message %d", div.Index), nil
	default:
		return "", nil
	}
}

// deliverToParked hands this turn's tool results to the parked query that owns them, with the steer pi injected
// alongside, and returns the stream the query continues on.
func (b *Bridge) deliverToParked(ctx context.Context, call *streamCall, parked parkedCall) *sdk.ModelEventStream {
	resultCtx, allResults := parked.query, parked.results

	// User messages (steer or follow-up) pi injected during the active query, appended alongside the tool result.
	var steer []any

	if call.lastRole() == kindUser {
		var err error

		steer, err = b.steerBlocks(call.messages)
		if err != nil {
			return errorStream(call.model, err.Error())
		}
	}

	b.claimCurrentPiStream(call.stream, "tool-result", resultCtx)
	resultCtx.resetTurnState(call.model)
	// Web tool results are Claude Code's own: nothing to deliver. With the stream attached and the turn reset, the
	// message it wrote meanwhile can flow.
	allResults = b.takeWebResults(resultCtx, allResults)
	resultCtx.mu.Lock()
	resultCtx.releaseHoldLocked()
	bind := resultCtx.bindRunSignal
	resultCtx.mu.Unlock()

	if bind != nil {
		bind(ctx, call.stream)
	}

	b.reportHeldRateLimit(resultCtx)
	// A rewrite that armed the mark after this query parked gets copied here, though markRebuildForSession usually
	// reaches it directly.
	b.armContextIfRewritten(resultCtx)
	// Delivery is detached because the steer must reach Claude Code's stdin before the tool result does
	// (deliverToolResults), while the provider still returns its stream synchronously. Aborts reach the query through
	// the run binder, not here.
	b.queries.Go(func() {
		defer b.recoverHandler("deliverToolResults")

		b.deliverToolResults(
			context.WithoutCancel(ctx), call.host, resultCtx, allResults, steer, nonSystem(call.messages),
		)
	})

	return call.stream
}

// completeQuery is the normal end of a query: record what the turn emitted, commit the recording, save it once the
// child exits, then finish the stream. A Claude Code session other than the one synced is a protocol violation: fatal,
// nothing committed, the turn still ends.
func (b *Bridge) completeQuery(
	q *QueryContext,
	client ccproto.Client,
	syncResult SyncResult,
	res consumeResult,
	commit func(bool),
	persist func() error,
) {
	if captured := res.CapturedSessionID; captured != "" && captured != syncResult.TargetSessionID {
		//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
		err := fmt.Errorf("Claude Code initialized unexpected session %s; expected %s", captured, syncResult.TargetSessionID)
		b.debugf("provider: %v", err)
		b.failStream(q, err)

		return
	}

	q.mu.Lock()
	if q.currentPiStream != nil {
		b.recordAssistantEmissionLocked(q)
	}

	sawResult := q.sawResult
	q.mu.Unlock()
	commit(!sawResult)
	// Completion waits for the save, so a failed one ends the turn with it. The child has its stdin ended by now;
	// closing makes sure it exits.
	closeCtx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	_ = client.Close(closeCtx) // nothing to do if close fails during teardown

	cancel()

	err := persist()
	if err != nil {
		b.debugf("provider: saving session state failed: %v", err)
		b.failStream(q, err)

		return
	}

	q.mu.Lock()
	if q.activeQuery == client {
		b.debugf("provider: clearing activeQuery before final stream completion")

		q.activeQuery = nil
	}

	stopReason, _ := q.turnOutput["stopReason"].(string)
	q.mu.Unlock()
	b.unregisterContext(q)
	b.finalizeCurrentStream(q, stopReason)
	b.debugf("query-end: outcome=complete ccSession=%s", short(syncResult.TargetSessionID))
}

// failStream ends the live pi stream with a query failure, leaving a turn whose stream already ended unchanged.
func (b *Bridge) failStream(q *QueryContext, failure error) {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.activeQuery = nil
	if q.turnOutput != nil && q.currentPiStream != nil {
		q.turnOutput["stopReason"] = kindError
		if q.turnOutput["errorMessage"] == nil {
			q.turnOutput["errorMessage"] = failure.Error()
		}

		q.endStreamLocked(map[string]any{keyType: kindError, keyReason: kindError, kindError: deepCopy(q.turnOutput)})
	}
}

func orDefault(effort string) string {
	if effort == "" {
		return "default"
	}

	return effort
}

func orNone(s string) string {
	if s == "" {
		return valueNone
	}

	return s
}

// sessionStorageVars are read by the bridge through PiG's own values to find Claude Code's session files; a child
// pointed elsewhere would resume a session the bridge never wrote.
//
//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var sessionStorageVars = []string{"CLAUDE_CONFIG_DIR", "HOME", "USERPROFILE"}

// providerEnv is pi's per-request provider env (a stored credential's `env`, or the caller's), as NAME=value entries
// for ccproto.Options.Env; an empty value unsets.
func providerEnv(options map[string]any) ([]string, error) {
	raw := obj(options["env"])
	if len(raw) == 0 {
		return nil, nil
	}

	var storage, env []string

	for _, name := range sortedKeys(raw) {
		if slices.Contains(sessionStorageVars, strings.ToUpper(name)) {
			storage = append(storage, name)
		}

		env = append(env, name+"="+str(raw[name]))
	}

	if len(storage) > 0 {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return nil, fmt.Errorf(
			"claude-bridge: provider env can't set %s; the bridge reads Claude Code's session files through PiG's own values",
			strings.Join(storage, ", "),
		)
	}

	return env, nil
}

// liveContexts are the queries in the routing set.
func (b *Bridge) liveContexts() []*QueryContext {
	b.mu.Lock()
	defer b.mu.Unlock()

	live := make([]*QueryContext, 0, len(b.contexts))
	for c := range b.contexts {
		live = append(live, c)
	}

	return live
}

// hasActiveQuery reports whether any registered query still has a Claude Code process.
func (b *Bridge) hasActiveQuery() bool {
	for _, c := range b.liveContexts() {
		c.mu.Lock()
		active := c.activeQuery != nil
		c.mu.Unlock()

		if active {
			return true
		}
	}

	return false
}

func (b *Bridge) contextStale(q *QueryContext) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	return q.historyStale
}

// armContextIfRewritten copies the session's rewrite mark onto q.
func (b *Bridge) armContextIfRewritten(q *QueryContext) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if _, ok := b.historyRewritten[q.piSessionID]; ok && !q.historyStale && q.piSessionID != "" {
		q.historyStale = true
	}
}

func (b *Bridge) hasRewriteMark(piSessionID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()

	_, ok := b.historyRewritten[piSessionID]

	return ok && piSessionID != ""
}

func (b *Bridge) clearRewriteMark(piSessionID string) {
	if piSessionID == "" {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	delete(b.historyRewritten, piSessionID)
}

// resolveExecutable finds the Claude Code binary once per process and, on that first resolution, warns about a binary
// older than the supported minimum. A missing binary fails the query, with a notice each time it is tried. ctx ending
// stops the version probe; nothing is cached then, so the next call probes again.
func (b *Bridge) resolveExecutable(ctx context.Context, host Host) (string, error) {
	// Single flight: concurrent first calls share one version probe.
	b.resolveMu.Lock()
	defer b.resolveMu.Unlock()

	b.mu.Lock()
	exe := b.executable
	b.mu.Unlock()

	if exe != "" {
		return exe, nil
	}

	configured := ""
	if p := b.deps.Config.Provider; p != nil && p.PathToClaudeCodeExecutable != nil {
		configured = *p.PathToClaudeCodeExecutable
	}

	exe, err := ccproto.ResolveExecutable(configured)
	if err == nil {
		var version string

		version, err = ccproto.Version(ctx, exe)

		switch {
		case err == nil:
			if ccproto.OlderThan(version, ccproto.MinVersion) {
				host.Notify(
					fmt.Sprintf(
						"Claude Code %s is older than the supported %s; update it. The bridge continues, but some behaviour may be "+
							"missing.",
						version,
						ccproto.MinVersion,
					),
					"warning",
				)
			}
		case ctx.Err() != nil:
			return "", ctx.Err()
		case !errors.Is(err, exec.ErrNotFound) && !errors.Is(err, fs.ErrNotExist):
			// A version the bridge cannot read does not stop the query; spawning reports a real failure.
			b.debugf("provider: cannot check the Claude Code version: %v", err)
			err = nil
		default:
		}
	}

	if err != nil {
		host.Notify(err.Error(), kindError)

		return "", err
	}

	b.mu.Lock()
	b.executable = exe
	b.mu.Unlock()

	return exe, nil
}
