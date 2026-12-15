package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime/debug"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccsession"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
)

// launch builds the MCP server and the prompt, spawns Claude Code and hands the query to its consumer. The returned
// stream is the call's own stream on success, or the failure to return.
//
//nolint:contextcheck,funlen // bounded by the process; port of the reference, its control flow stays comparable
func (r *freshRun) launch(ctx context.Context) *sdk.ModelEventStream {
	b := r.b

	mcpServer, err := b.buildMcpServer(r.tools.served, r.q)
	if err != nil {
		r.cleanupCreated()

		return errorStream(r.model, err.Error())
	}

	// A nil server stored in the interface field would read as non-nil, so only a real one is kept.
	if mcpServer != nil {
		r.mcpServer = mcpServer
	}

	// Always a prompt stream rather than a one-shot prompt: a parked input is what lets steers reach Claude Code's
	// stdin mid-turn.
	promptStream := newPromptStream()

	var promptContent any = r.promptBlocks
	if r.promptBlocks == nil {
		promptContent = []any{map[string]any{"type": "text", "text": r.promptText}}
	}

	// A durable tool-result continuation has no user slot. Its synthetic instruction belongs to the following
	// assistant's boundary, not the imported prior result. Like a steer, the prompt is recorded only on CC's replay
	// acknowledgement or, when CC never replays it, on the query's first output (tapRecording): a stdin write does not
	// prove CC persisted its record.
	promptUUID := newUUID()

	err = r.recording.Users(r.history, turnStart(r.history), promptUUID, false, false)
	if err != nil {
		r.cleanupCreated()

		return errorStream(r.model, err.Error())
	}

	r.q.turnOpener = promptUUID

	opts, handlers := r.spawnOptions()

	// The query outlives this call, so its process runs on its own context; abort cancels it. Until the stream takes
	// over below, the call's abort reaches the start-up too.
	queryCtx, cancelQuery := context.WithCancel(context.Background())
	stopStartupAbort := context.AfterFunc(ctx, cancelQuery)
	//nolint:contextcheck // the call is bounded by the process
	client, err := b.deps.Spawn(queryCtx, opts, handlers)

	stopStartupAbort()

	if err != nil {
		cancelQuery()
		r.cleanupCreated()

		if ctx.Err() != nil {
			b.debugf("provider: aborted while Claude Code started: %v", err)

			return abortedStream(r.model)
		}

		return errorStream(r.model, fmt.Sprintf("start Claude Code: %v", err))
	}

	q := r.q

	b.claimCurrentPiStream(r.stream, "fresh-query", q)
	q.resetTurnState(r.model)
	q.mu.Lock()
	q.model = r.model
	q.promptStream = promptStream
	q.activeQuery = client
	q.mu.Unlock()
	b.registerContext(q)
	b.queries.Add(queryGoroutines)

	go func() {
		defer b.queries.Done()
		defer b.recoverHandler("initial prompt push")

		msg := userMessage(promptContent, "")
		msg.UUID = promptUUID

		err := promptStream.Push(queryCtx, msg)
		if err != nil {
			b.debugf("provider: initial prompt push rejected: %v", err)
		}
	}()

	r.run(ctx, queryCtx, cancelQuery, client)

	return r.stream
}

// spawnOptions builds the Claude Code launch options and handlers for this query and logs the launch.
//
//nolint:funlen // port of the reference; its control flow stays comparable
func (r *freshRun) spawnOptions() (ccproto.Options, ccproto.Handlers) {
	b := r.b
	providerSettings := b.deps.Config.Provider

	// --strict-mcp-config makes Claude Code use only the servers passed programmatically: filesystem MCP entries are
	// pure token overhead since pi executes the tools.
	strictMcp := providerSettings == nil || providerSettings.StrictMcpConfig == nil || *providerSettings.StrictMcpConfig
	effort := effortForReasoning(r.model, r.options["reasoning"])
	cliModel := r.cliModel

	extraArgs := []ccproto.ExtraArg{{Key: "model", Value: &cliModel}, {Key: "replay-user-messages"}}
	if strictMcp {
		extraArgs = append(extraArgs, ccproto.ExtraArg{Key: "strict-mcp-config"})
	}

	if effort != "" {
		// Opus 4.7 defaults thinking.display to "omitted"; summarized makes thinking_delta events arrive.
		summarized := "summarized"
		extraArgs = append(extraArgs, ccproto.ExtraArg{Key: "thinking-display", Value: &summarized})
	}

	// includeGitInstructions false drops the gitStatus block from the preset: a git-state transition would rewrite it
	// and bust the prompt cache from there on.
	settings := config.ClaudeCodeSettings(providerSettings)
	settings["claudeMdExcludes"] = claudeMdExcludes
	settings["includeGitInstructions"] = false
	// A user's output style is persona text written for standalone Claude Code; PiG owns the persona here.
	settings["outputStyle"] = "default"
	b.applyFastMode(settings)
	b.applyPromptCacheTTL(settings)

	debugFile, onStderr := b.cliDebugOptions("provider")
	opts := ccproto.Options{
		Owner:      b,
		Executable: r.exe, Cwd: r.cwd, Env: r.env, Effort: effort, Resume: r.syncResult.SessionID,
		ThinkingDisabled: thinkingDisabledForReasoning(r.model, r.options["reasoning"]),
		// User settings only (pi-claude-bridge #198): a repo's .claude/settings.json and settings.local.json can carry
		// hooks, apiKeyHelper, env and plugins, and Claude Code trusts the workspace when it isn't interactive, so they
		// would run with no prompt. ~/.claude/settings.json still loads: Bedrock/Vertex users keep env and apiKeyHelper
		// there.
		SettingSourcesSet: true, SettingSources: []string{"user"},
		Tools: r.tools.builtin, ToolsSet: true, PermissionMode: "bypassPermissions", IncludePartialMessages: true,
		Settings: settings, DebugFile: debugFile, AppendSystemPrompt: r.systemPromptAppend, ExtraArgs: extraArgs,
	}

	if r.syncResult.ForkAt != "" {
		opts.ForkSession, opts.ResumeSessionAt = true, r.syncResult.ForkAt
	}

	// --session-id names a fresh launch or a fork's target; a prewritten import resumes its own id, and CC rejects
	// --session-id beside it.
	if r.syncResult.Created && (r.syncResult.SessionID == "" || r.syncResult.ForkAt != "") {
		opts.SessionID = r.syncResult.TargetSessionID
	}

	handlers := ccproto.Handlers{OnStderr: onStderr}

	if r.mcpServer != nil {
		mcpServer := r.mcpServer
		opts.SDKMcpServers = []string{convert.MCPServerName}
		handlers.OnMcpMessage = func(
			ctx context.Context, serverName string, message json.RawMessage,
		) (json.RawMessage, bool, error) {
			if serverName != convert.MCPServerName {
				return nil, false, fmt.Errorf("%w: %s", errSDKServerNotFound, serverName)
			}

			return mcpServer.Handle(ctx, message)
		}
	}

	b.debugf(
		"provider: fresh query model=%s msgs=%d tools=%d resume=%s fork=%s effort=%s strictMcp=%t piSession=%s prompt=%s",
		r.cliModel, len(r.messages), len(r.tools.served), orNone(short(r.syncResult.SessionID)),
		orNone(short(r.syncResult.ForkAt)), orDefault(effort), strictMcp, orNone(r.piSessionID),
		truncateRunes(r.promptText, promptLogRunes),
	)

	return opts, handlers
}

// run wires the session bookkeeping and the abort of a started query, then consumes it on a goroutine of its own.
//
// Every commit ends this query's writing (abort, discard, failure, completion), so later readers of its file wait for
// the child to exit. Memory is authoritative at once; the file is saved after exit, since a replayed uuid can precede
// its record on disk and a pointer saved earlier could outlive a crash naming records that never land.
//
//nolint:cyclop,funlen,gocognit // port of the reference; its control flow stays comparable
func (r *freshRun) run(ctx, queryCtx context.Context, cancelQuery context.CancelFunc, client ccproto.Client) {
	b, q, recording, syncResult := r.b, r.q, r.recording, r.syncResult
	piSessionID := r.piSessionID
	target := syncResult.TargetSessionID
	exited := client.Done()
	stopWriting := func() { b.setWriter(target, exited) }

	var (
		commitMu sync.Mutex
		unsaved  *SessionState
	)

	expected := syncResult.State

	commit := func(dirty bool) {
		stopWriting()
		commitMu.Lock()
		defer commitMu.Unlock()

		if !dirty && (recording.HasGaps() || (syncResult.Created && !recording.HasProgress())) {
			// Costs the next turn a prefix write.
			b.debugf("recording: clean end left messages unrecorded piSession=%s", orNone(piSessionID))
		}

		if piSessionID == "" || b.sessionStateFor(piSessionID) != expected ||
			(syncResult.Created && !recording.HasProgress()) {
			return
		}

		state := &SessionState{
			CCSessionID: target, Cwd: r.cwd, Model: r.cliModel, PromptDigest: r.promptDigest,
			Recording: recording.Recorded(), DirtyTail: dirty || b.contextStale(q) || recording.HasGaps(),
		}
		b.setSessionStateFor(piSessionID, state)
		expected, unsaved = state, state
		b.debugf("session-recorded: ccSession=%s digests=%d dirtyTail=%t piSession=%s",
			short(target), len(state.Digests), state.DirtyTail, piSessionID)
	}

	// persist saves the latest committed snapshot once the child has exited, and only while it is still the session's
	// current one.
	persist := func() error {
		<-exited
		commitMu.Lock()
		state := unsaved
		unsaved = nil
		commitMu.Unlock()

		if state == nil || piSessionID == "" || b.sessionStateFor(piSessionID) != state {
			return nil
		}

		return SaveSessionState(b.deps.AgentDir, piSessionID, *state)
	}

	q.mu.Lock()
	q.commitRecording = commit
	q.mu.Unlock()

	var abortOnce sync.Once

	onAbort := func() {
		abortOnce.Do(func() {
			// context.AfterFunc runs this on a goroutine of its own.
			defer b.recoverHandler("abort")
			// The final snapshot for an aborted query, before anything is torn down.
			commit(true)
			b.unregisterContext(q)
			q.mu.Lock()
			q.turnToolCallIDs = []string{}
			q.mu.Unlock()
			b.drainForAbort(q)
			// Interrupt asks the CLI to stop gracefully and close kills it; both are needed.
			b.killClient(ctx, client)
			cancelQuery()
		})
	}
	stopOwnerAbort := context.AfterFunc(ctx, onAbort)
	bind, unbind := b.newRunBinder(ctx, q, onAbort)

	q.mu.Lock()
	q.bindRunSignal = bind
	q.abort = onAbort
	q.mu.Unlock()

	//nolint:contextcheck // the call is bounded by the process
	complete := func(res consumeResult) { b.completeQuery(q, client, syncResult, res, commit, persist) }

	go func() {
		defer b.queries.Done()
		defer func() {
			if rec := recover(); rec != nil {
				b.debugf("provider: recovered from panic: %v\n%s", rec, debug.Stack())
			}

			stopOwnerAbort()
			unbind()
			q.mu.Lock()
			q.bindRunSignal = nil
			q.commitRecording = nil
			q.mu.Unlock()
			cancelQuery()
			stopWriting()

			err := persist()
			if err != nil {
				b.debugf("provider: saving session state after exit: %v", err)
			}

			if syncResult.Created && !recording.HasProgress() {
				err := ccsession.Delete(target, r.cwd, b.accountDir(piSessionID))
				if err != nil {
					b.debugf("provider: could not delete session %s without progress: %v", short(target), err)
				} else {
					b.debugf("provider: deleted session %s: no complete assistant progress", short(target))
				}
			}

			b.releaseWriter(target, exited)
		}()

		b.runConsume(queryCtx, r.host, q, client, complete)
	}()
}

const (
	// queryGoroutines is the number of goroutines a launched query registers with b.queries.
	queryGoroutines = 2
	// promptLogRunes caps the prompt text the launch log line shows.
	promptLogRunes = 60
)
