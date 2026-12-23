package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"runtime/debug"
	"sync"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/ccsession"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/config"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/convert"
)

// Positions and bits of the version and variant fields of an RFC 4122 version 4 UUID.
const (
	uuidVersionByte    = 6
	uuidVariantByte    = 8
	uuidVersion4       = 0x40
	uuidVariantRFC4122 = 0x80
)

// accountDir is the pi session's Claude config directory, or "" for the process's own.
func (b *Bridge) accountDir(piSessionID string) string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.accountDirs[piSessionID]
}

// accountEnv adds the session's CLAUDE_CONFIG_DIR to a child's environment.
func (b *Bridge) accountEnv(piSessionID string, env []string) []string {
	if dir := b.accountDir(piSessionID); dir != "" {
		return append(env, "CLAUDE_CONFIG_DIR="+dir)
	}

	return env
}

// currentPlan is the plan the usage events name.
func (b *Bridge) currentPlan() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.plan
}

// launch builds the MCP server and the prompt, spawns Claude Code and hands the query to its consumer.
func (r *freshRun) launch(ctx context.Context) *sdk.ModelEventStream { //nolint:contextcheck,funlen // reference shape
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

	// A prompt stream, not a one-shot prompt, so steers reach stdin mid-turn.
	promptStream := newPromptStream()

	var promptContent any = r.promptBlocks
	if r.promptBlocks == nil {
		promptContent = []any{map[string]any{"type": "text", "text": r.promptText}}
	}

	// A durable tool-result continuation has no user slot.
	promptUUID := newUUID()

	err = r.recording.Users(r.history, turnStart(r.history), promptUUID, false, false)
	if err != nil {
		r.cleanupCreated()

		return errorStream(r.model, err.Error())
	}

	r.q.turnOpener = promptUUID

	opts, handlers := r.spawnOptions()

	// The query outlives this call, so its process runs on its own context; abort cancels it.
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
func (r *freshRun) spawnOptions() (ccproto.Options, ccproto.Handlers) { //nolint:funlen // port of the reference
	b := r.b
	providerSettings := b.deps.Config.Provider

	// --strict-mcp-config: PiG runs the tools, so filesystem MCP servers would only cost tokens.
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

	// Without gitStatus in the preset, a git change does not break the prompt cache.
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
		// User settings only: a repository's .claude settings could run hooks without a prompt (pi-claude-bridge #198).
		SettingSourcesSet: true, SettingSources: []string{"user"},
		Tools: []string{}, ToolsSet: true, PermissionMode: "bypassPermissions", IncludePartialMessages: true,
		Settings: settings, DebugFile: debugFile, AppendSystemPrompt: r.systemPromptAppend, ExtraArgs: extraArgs,
	}

	if r.syncResult.ForkAt != "" {
		opts.ForkSession, opts.ResumeSessionAt = true, r.syncResult.ForkAt
	}

	// --session-id names a new launch or fork. Claude Code rejects it on a resumed import.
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

// run starts the query and consumes it on its own goroutine.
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

	// persist saves the snapshot after the child exits, if it is still current.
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
			// The cancel comes first: the end of the killed client must not read as the end of the turn.
			cancelQuery()
			b.killClient(ctx, client)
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
			abortOnce.Do(func() {}) // waits for an abort that is running, and leaves a later one nothing to do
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
