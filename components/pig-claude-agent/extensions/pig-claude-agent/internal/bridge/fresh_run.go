package bridge

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"runtime/debug"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/modelpolicy"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/promptcapture"
)

// Static causes of bridge failures. Callers wrap them with the detail that varies and test them with errors.Is.
var (
	errNoSessionHeader = errors.New("no session header")
	errInternal        = errors.New("claude bridge internal error")
	errQueryEnded      = errors.New("query ended")
	//nolint:staticcheck // error text kept as the reference words it
	errOperationAborted  = errors.New("Operation aborted")
	errConversationEdit  = errors.New("conversation rewritten")
	errSummaryMessages   = errors.New("isolatedStreamFn: expected exactly 1 user message")
	errSummaryPrompt     = errors.New("isolatedStreamFn: summarization prompt is empty")
	errPromptContent     = errors.New("extractUserPromptBlocks: user message content must be a string or block array")
	errSDKServerNotFound = errors.New("SDK MCP server not found")
	errPromptStream      = errors.New("prompt stream failed")
	errSessionCut        = errors.New("invalid session cut count")
	errBoundaryAbsent    = errors.New("absent from the transcript")
	errNullBoundary      = errors.New("cannot resolve a null or empty session boundary")
	errCutLaterContent   = errors.New("session cut includes later pi content")
	errEmptyKey          = errors.New("must be a non-empty string")
	errOneOffPrompt      = errors.New("runIsolatedSummary: one-off summary without a user prompt (last message is " +
		"not user?)")
)

// freshRun is one fresh Claude Code query being started for a provider call.
type freshRun struct {
	*streamCall

	b                   *Bridge
	unparkedToolResult  bool
	rewrittenUnderQuery bool

	tools              mcpToolSet
	systemPromptAppend string
	exe                string
	env                []string
	cwd                string
	cliModel           string
	promptDigest       string
	syncResult         SyncResult
	history            []map[string]any
	recording          *LiveRecording
	promptText         string
	promptBlocks       []any
	q                  *QueryContext
	mcpServer          interface {
		Handle(ctx context.Context, message json.RawMessage) (json.RawMessage, bool, error)
	}
}

// consumeQuery reads client's frames until the query ends and maps them to pi events on q.currentPiStream.
func (b *Bridge) consumeQuery(
	ctx context.Context, host Host, q *QueryContext, client ccproto.Client,
) (res consumeResult) {
	defer func() {
		if r := recover(); r != nil {
			b.debugf("consumeQuery: recovered from panic: %v\n%s", r, debug.Stack())
			res.Failure = fmt.Errorf("%w: %v", errInternal, r)
		}

		q.mu.Lock()
		res.Abandoned = q.abandoned
		q.mu.Unlock()
	}()

	recordPath := os.Getenv("CLAUDE_BRIDGE_RECORD_STREAM")
	frames := client.Frames()

	for {
		raw, more := b.nextFrame(ctx, client, frames, &res)
		if !more {
			break
		}
		// CLAUDE_BRIDGE_RECORD_STREAM=<path> appends every frame, one per line, so replay fixtures can be captured from
		// real Claude Code output.
		if recordPath != "" {
			b.recordFrame(recordPath, raw)
		}

		if b.consumeRaw(ctx, host, q, raw, &res) {
			break
		}
	}

	b.debugf(
		"consumeQuery: frame loop exited, aborted=%t, capturedSessionId=%s", ctx.Err() != nil, short(res.CapturedSessionID),
	)

	return res
}

// prepare resolves what the process needs before anything is claimed or reset: the tools, the system prompt append, the
// executable and the environment. A non-nil stream is the failure to return.
func (r *freshRun) prepare(ctx context.Context) *sdk.ModelEventStream {
	b := r.b
	// Resolved first: an unaccountable system prompt fails this query before anything is claimed or reset, leaving no
	// half-built query behind.
	r.tools = resolveMcpTools(r.piContext)

	failed := r.resolvePromptAppend()
	if failed != nil {
		return failed
	}

	exe, err := b.resolveExecutable(ctx, r.host)
	if err != nil {
		if ctx.Err() != nil {
			return abortedStream(r.model)
		}

		return errorStream(r.model, err.Error())
	}

	r.exe = exe

	env, err := providerEnv(r.options)
	if err != nil {
		return errorStream(r.model, err.Error())
	}

	r.env = b.accountEnv(r.piSessionID, env) // pigpen: account profiles

	// Readers of a session file wait for the child last writing it to exit, never just for the end of its frames.
	if before := b.sessionStateFor(r.piSessionID); before != nil {
		err = b.waitForSessionWriter(ctx, before.CCSessionID)
		if err != nil {
			return abortedStream(r.model)
		}
	}

	return nil
}

// resolvePromptAppend derives the system prompt Claude Code is sent from what pi loaded for this run.
func (r *freshRun) resolvePromptAppend() *sdk.ModelEventStream {
	b := r.b

	readTool := valueNone

	for _, tool := range r.tools.served {
		if tool[keyName] == "read" {
			readTool = "mcp"
		}
	}
	// Built from what pi loaded for this run, so --no-context-files and --no-skills reach Claude Code by leaving
	// nothing to forward.
	systemPrompt := str(r.piContext["systemPrompt"])

	capture, err := b.captures.ResolveOrDerive(systemPrompt)
	if err == nil && capture != nil {
		r.systemPromptAppend, err = promptcapture.ProjectPromptCapture(
			capture, readTool, config.DebugLogPath(b.deps.AgentDir),
		)
	}

	if err == nil {
		return nil
	}
	// The resolution and the sendability guard stop a turn that would lose its instructions or leak pi's harness text.
	results, _ := convert.ExtractAllToolResults(r.messages)
	b.diagDump("prompt_capture_unresolved", map[string]any{
		"promptChars": len([]rune(systemPrompt)), "knownKeys": b.captures.Size(),
		"reentrantUserQuery": b.hasActiveQuery() && r.lastRole() == kindUser && len(results) == 0,
		kindError:            err.Error(),
	})

	return errorStream(r.model, err.Error())
}

// syncSession brings Claude Code's session in line with pi's history and builds the query's context, prompt and MCP
// server. A non-nil stream is the failure to return.
func (r *freshRun) syncSession() *sdk.ModelEventStream {
	b := r.b

	r.cwd = b.sessionCwdFor(r.piSessionID)
	// cliModel is the id sent to Claude Code (may carry [1m]); model["id"] is the pi-registered id.
	r.cliModel = modelpolicy.ClaudeCodeModelID(str(r.model["id"]), b.longContext)
	// Read before the sync: with no query parked (an overflow retried after
	// compaction), the session's mark is the only sign of the rewrite.
	historyRewritten := r.rewrittenUnderQuery || b.hasRewriteMark(r.piSessionID)
	sum := sha256.Sum256([]byte(r.systemPromptAppend))
	r.promptDigest = hex.EncodeToString(sum[:])

	var err error

	r.syncResult, err = b.syncSharedSession(
		r.host, r.piSessionID, r.messages, r.tools.toSdk, r.cwd, r.cliModel, r.promptDigest,
	)
	if err != nil {
		return errorStream(r.model, err.Error())
	}
	// This query starts from the history pi has now: consume this session's armed rewrite; a sibling session's stays
	// armed for its own queries.
	b.clearRewriteMark(r.piSessionID)

	r.history = nonSystem(r.messages)

	r.recording, err = NewLiveRecording(&r.syncResult.Recorded, r.history)
	if err != nil {
		return errorStream(r.model, err.Error())
	}

	err = r.resolvePrompt(historyRewritten)
	if err != nil {
		r.cleanupCreated()

		return errorStream(r.model, err.Error())
	}

	r.q = newQueryContext()
	r.q.recording = r.recording
	r.q.piSessionID = r.piSessionID
	r.q.customToolNameToPi = r.tools.toPi

	if r.promptText == "" && r.promptBlocks == nil {
		r.recoverEmptyPrompt()
	}

	return nil
}

// cleanupCreated deletes a session this sync created but that never launched.
func (r *freshRun) cleanupCreated() {
	if !r.syncResult.Created {
		return
	}

	err := ccsession.Delete(r.syncResult.TargetSessionID, r.cwd, r.b.accountDir(r.piSessionID))
	if err != nil {
		r.b.debugf("provider: could not delete unlaunched session %s: %v", short(r.syncResult.TargetSessionID), err)
	}
}

// resolvePrompt reads the prompt of the turn, and for a turn that continues past a rewrite or a resume, which ends at
// its tool result rather than at a prompt, says what happened.
func (r *freshRun) resolvePrompt(historyRewritten bool) error { //nolint:revive // reference shape
	var err error

	r.promptBlocks, err = r.b.extractUserPromptBlocks(r.messages)
	if err != nil {
		return err
	}

	r.promptText = extractUserPrompt(r.messages)

	hasPrompt := func() bool { return r.promptText != "" || r.promptBlocks != nil }

	if historyRewritten && !hasPrompt() {
		r.promptText = continueAfterRewritePrompt

		r.b.debugf("provider: continuing the turn after a rewritten history, %d msgs rebuilt", len(r.messages))
	}

	if r.unparkedToolResult && !hasPrompt() {
		r.promptText = continueAfterResumePrompt

		r.b.debugf("provider: resuming the turn at a tool result with no parked query, %d msgs", len(r.messages))
	}

	return nil
}

// recoverEmptyPrompt handles an empty prompt, which means the last context message isn't a user message: it records a
// diagnostic and recovers with a continuation prompt so Claude Code is not sent an empty text block.
func (r *freshRun) recoverEmptyPrompt() {
	b := r.b

	roles := make([]string, len(r.messages))
	for i, m := range r.messages {
		roles[i] = fmt.Sprintf("[%d]%v", i, m["role"])
	}

	var shared any
	if st := b.sessionStateFor(r.piSessionID); st != nil {
		shared = map[string]any{"sessionId": short(st.CCSessionID), "recorded": len(st.Digests)}
	}

	b.diagDump("empty_prompt", map[string]any{
		"contextLength": len(r.messages), "lastMsgRole": r.lastRole(), "isReentrant": b.hasActiveQuery(),
		"activeQueryContexts": len(b.liveContexts()), "activeQueryExists": r.q.activeQuery != nil,
		"sharedSession": shared, "messageRoles": strings.Join(roles, " "),
	})

	r.promptText = "[continue]"
}

const (
	// queryGoroutines is the number of goroutines a launched query registers with b.queries.
	queryGoroutines = 2
	// promptLogRunes caps the prompt text the launch log line shows.
	promptLogRunes = 60
)
