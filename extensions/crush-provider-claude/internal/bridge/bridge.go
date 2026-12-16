// Package bridge is the port of pi-claude-bridge's src/index.ts core: per-session state, cwd tracking and the
// shared-session sync that decides how a Claude Code session file follows pi's history.
package bridge

import (
	"bufio"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"math"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"slices"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccsession"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/digest"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/mcptools"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/modelpolicy"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/promptcapture"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/trace"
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

// SetPlan replaces the plan the usage events name, for a session on another account.
func (b *Bridge) SetPlan(plan string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.plan = plan
}

// Plan is the plan as configured or detected, "" while unknown.
func (b *Bridge) Plan() string { return b.currentPlan() }

// currentPlan is the plan the usage events name.
func (b *Bridge) currentPlan() string {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.plan
}

// SwitchAccount moves a pi session to another Claude config directory at once: the session's live Claude Code is
// closed, and the next turn starts Claude Code on the new directory, where the missing transcript makes the sync import
// the session's history. "" is the process's own directory.
func (b *Bridge) SwitchAccount(piSessionID, dir string) {
	b.SetAccountDir(piSessionID, dir)
	b.closeSessionQueries(piSessionID)
}

// Goroutines of one query (port of index.ts consumeQuery and the lifecycle around it):
//   - the consume goroutine (runConsume) is the only reader of client.Frames() and
//     the only caller of the stream processors; it also tears the query down;
//   - the writer goroutine (pumpPrompt) is the only caller of client.WriteUser and
//     EndInput, fed by the PromptStream;
//   - MCP handler goroutines (toolCallHandler) are started by the client and park
//     on a per-call channel until deliverToolResults or releasePendingToolCalls
//     answers them.
// Locks: q.mu guards QueryContext state and is never held across Push, Notify, WriteUser, a channel operation or a call
// that takes Bridge.mu.

// consumeResult is how a consumed query ended.
type consumeResult struct {
	// CapturedSessionID is the id of the system/init frame, "" when none came.
	CapturedSessionID string
	// Failure is why the query ended in failure, nil for a normal end.
	Failure error
	// Abandoned: discardRewrittenQuery killed the query; its replacement owns the session and the stream.
	Abandoned bool
}

// resultError is a failure Claude Code reported in an error result frame.
type resultError struct{ text string }

func (e *resultError) Error() string { return e.text }

// exitError is the Claude Code process exiting abnormally.
type exitError struct{ err error }

func (e *exitError) Error() string { return e.err.Error() }

func (e *exitError) Unwrap() error { return e.err }

const closeTimeout = 10 * time.Second

// Runes of a rate-limit event, a tool result and a steer shown in a log line.
const (
	rateLimitLogRunes  = 300
	toolResultLogRunes = 200
	steerLogRunes      = 60
)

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

// nextFrame waits for the next frame.
func (b *Bridge) nextFrame(
	ctx context.Context, client ccproto.Client, frames <-chan json.RawMessage, res *consumeResult,
) (raw json.RawMessage, more bool) {
	select {
	case <-ctx.Done():
		return nil, false
	case r, open := <-frames:
		if !open {
			err := b.awaitExit(ctx, client)
			if err != nil {
				res.Failure = err
			}

			return nil, false
		}

		return r, true
	}
}

// consumeRaw decodes one frame and runs it through the stages of the loop; it reports whether the query is over.
func (b *Bridge) consumeRaw(
	ctx context.Context, host Host, q *QueryContext, raw json.RawMessage, res *consumeResult,
) (stop bool) {
	if ctx.Err() != nil {
		return true
	}

	var frame map[string]any

	err := json.Unmarshal(raw, &frame)
	if err != nil {
		b.debugf("consumeQuery: skipping malformed frame: %v", err)

		return false
	}

	b.holdForPi(ctx, q, frame)

	if ctx.Err() != nil || q.isAbandoned() {
		return true
	}

	b.tapRecording(q, frame)
	b.reportHeldRateLimit(q)

	if ctx.Err() != nil || q.isAbandoned() {
		return true
	}

	return b.consumeFrame(ctx, host, q, frame, res)
}

func (b *Bridge) recordFrame(path string, raw json.RawMessage) {
	err := appendLog(path, append(append([]byte{}, raw...), '\n'))
	if err != nil {
		b.debugf("consumeQuery: cannot record frame: %v", err)
	}
}

// awaitExit waits for the process to exit once its frames ended.
func (b *Bridge) awaitExit(ctx context.Context, client ccproto.Client) error {
	select {
	case <-client.Done():
	case <-ctx.Done():
	}
	// An abort wins over the exit it may have caused, as wasAborted does in the TypeScript, whichever of the two the
	// select saw first.
	if ctx.Err() != nil {
		//nolint:nilerr // a cancelled context ends the call quietly, as the reference does
		return nil
	}

	err := client.Wait()
	if err == nil {
		return nil
	}

	if tail := strings.TrimSpace(client.StderrTail()); tail != "" && !strings.Contains(err.Error(), tail) {
		err = fmt.Errorf("%w\nstderr: %s", err, tail)
	}

	return &exitError{err: err}
}

// consumeFrame handles one frame and reports whether the query is over.
func (b *Bridge) consumeFrame(
	ctx context.Context, host Host, q *QueryContext, frame map[string]any, res *consumeResult,
) (stop bool) {
	typ := str(frame[keyType])
	if typ == kindUser && topLevel(frame) {
		b.answerWebCalls(frame)
	}

	// Lifecycle frames come before the currentPiStream gate: everything below it is content, which has nowhere to go
	// once a turn ended on a tool call.
	switch typ {
	case kindResult:
		if b.consumeResultFailure(q, frame, res) {
			return true
		}
	case "rate_limit_event":
		b.consumeRateLimitEvent(ctx, host, q, frame)

		return false
	case "system":
		if frame["subtype"] == "init" {
			b.refreshTurnUsage(ctx, host, q)
		}
	default:
		// Content frames pass the gate below.
	}

	q.mu.Lock()
	open := q.currentPiStream != nil && q.turnOutput != nil
	q.mu.Unlock()

	if open {
		b.consumeContent(q, typ, frame, res)
	}

	return false
}

// consumeResultFailure handles a result frame before the gate and reports whether it failed the query.
func (b *Bridge) consumeResultFailure(q *QueryContext, frame map[string]any, res *consumeResult) (failed bool) {
	// The failure a result carries is the only record the turn failed at all; it is handled before the gate so a
	// failure at a tool boundary is not lost.
	q.mu.Lock()
	model := q.model
	q.mu.Unlock()
	b.logServedContextWindow(kindResult, frame, model)
	failure, failed := resultErrorText(frame)

	q.mu.Lock()
	ps, steers := q.promptStream, len(q.pendingSteerUUIDs)
	q.mu.Unlock()
	// A result ends a turn, not necessarily the query: steers not yet replayed can still start a later turn.
	if (failed || steers == 0) && ps != nil {
		ps.End()
	}

	if !failed {
		return false
	}

	q.mu.Lock()
	// Consume the rejection with the failure it caused, so a later unrelated failure on this query does not inherit the
	// label.
	if q.rateLimitRejection != nil {
		failure = describeRateLimitFailure(*q.rateLimitRejection, failure)
		q.rateLimitRejection = nil
	}
	// Only while the turn's stream is open: once ended, turnOutput is the message pi already recorded.
	if q.turnOutput != nil && q.currentPiStream != nil {
		q.turnOutput["stopReason"] = kindError
		q.turnOutput["errorMessage"] = failure
	}
	q.mu.Unlock()
	b.debugf("consumeQuery: error result, subtype=%v, error=%s", frame["subtype"], failure)
	// The failure ends the query; Claude Code would still run a queued steer whose stop reason would overwrite this
	// one.
	res.Failure = &resultError{text: failure}

	return true
}

// refreshTurnUsage asks the turn's Claude Code for the plan's usage as the turn starts, while its stdin is open; the
// reply arrives as the model streams. Claude Code's rate_limit_event carries a utilization only near a threshold, so
// this is what keeps the quota current after every turn.
func (b *Bridge) refreshTurnUsage(ctx context.Context, host Host, q *QueryContext) {
	q.mu.Lock()
	client := q.activeQuery
	q.mu.Unlock()

	if client != nil {
		b.refreshUsage(ctx, host, client, nil)
	}
}

// consumeRateLimitEvent reports a rate_limit_event frame.
func (b *Bridge) consumeRateLimitEvent(ctx context.Context, host Host, q *QueryContext, frame map[string]any) {
	info := obj(frame["rate_limit_info"])
	b.debugf("consumeQuery: rate_limit_event %s", truncateRunes(jsonForLog(info), rateLimitLogRunes))

	if info != nil {
		b.handleRateLimitEvent(ctx, host, q, parseRateLimitInfo(info))
	} else {
		b.reportHeldRateLimit(q)
	}
}

// consumeContent maps a content frame to pi events; the pi stream is open.
func (b *Bridge) consumeContent(q *QueryContext, typ string, frame map[string]any, res *consumeResult) {
	switch typ {
	case kindStreamEvent:
		b.processStreamEvent(q, frame)
	case kindAssistant:
		// A completed echo can trail tool-result delivery.
		q.mu.Lock()
		step := q.assistantSteps[str(obj(frame[keyMessage])["id"])]
		emitted := step != nil && step.emitted != nil
		q.mu.Unlock()

		if !emitted {
			b.processAssistantMessage(q, frame)
		}
	case kindResult:
		b.pushResultText(q, frame)
	case "system":
		if id := str(frame["session_id"]); frame["subtype"] == "init" && id != "" {
			res.CapturedSessionID = id
		}
	case kindUser:
		// Prompt and tool-result echoes carry no content events; replay acknowledgements were handled above the gate.
	default:
		b.debugf("consumeQuery: unhandled SDK message type %v", frame[keyType])
	}
}

// pushResultText is the success path: it pushes the result text when no stream event delivered it.
func (b *Bridge) pushResultText(q *QueryContext, frame map[string]any) {
	q.mu.Lock()
	defer q.mu.Unlock() // a panic below must not leave q.mu held for failQuery

	if b.resultFallbackHook != nil {
		b.resultFallbackHook()
	}

	if q.currentPiStream == nil || q.turnOutput == nil || q.turnSawStreamEvent || frame["subtype"] != subtypeOK {
		return
	}

	q.ensureTurnStartedLocked()

	text := str(frame[kindResult])
	idx := q.addBlockLocked(map[string]any{keyType: kindText, kindText: text})
	q.emitLocked("text_start", idx, nil)
	q.emitLocked("text_delta", idx, map[string]any{keyDelta: text})
	q.emitLocked("text_end", idx, map[string]any{keyContent: text})
}

// jsonForLog renders v as JSON for a log line; an unencodable value logs its encoding error.
func jsonForLog(v any) string {
	data, err := json.Marshal(v)
	if err != nil {
		return err.Error()
	}

	return string(data)
}

func truncateRunes(s string, n int) string {
	if r := []rune(s); len(r) > n {
		return string(r[:n])
	}

	return s
}

// Positions and bits of the version and variant fields of an RFC 4122 version 4 UUID.
const (
	uuidVersionByte    = 6
	uuidVariantByte    = 8
	uuidVersion4       = 0x40
	uuidVariantRFC4122 = 0x80
)

// debugf appends a timestamped line to the debug log when Deps.Debug is set.
func (b *Bridge) debugf(format string, args ...any) {
	if !b.deps.Debug {
		return
	}

	line := fmt.Sprintf("[%s] %s\n", b.deps.Now().UTC().Format("2006-01-02T15:04:05.000Z"), fmt.Sprintf(format, args...))
	_ = appendLog(config.DebugLogPath(b.deps.AgentDir), []byte(line)) // the debug log is best effort
}

// appendLog appends data to the log at path, creating its directory and the file private to the user.
func appendLog(path string, data []byte) error {
	//nolint:gosec // G703: the path comes from the agent directory, not from untrusted input
	err := os.MkdirAll(filepath.Dir(path), logDirMode)
	if err != nil {
		return fmt.Errorf("create log directory for %s: %w", path, err)
	}

	//nolint:gosec // G703: the path comes from the agent directory, not from untrusted input
	f, err := os.OpenFile(filepath.Clean(path), os.O_APPEND|os.O_CREATE|os.O_WRONLY, logFileMode)
	if err != nil {
		return fmt.Errorf("open log %s: %w", path, err)
	}

	_, writeErr := f.Write(data)
	closeErr := f.Close()

	return errors.Join(writeErr, closeErr)
}

// cliDebugOptions returns the file the Claude CLI should write its own debug log to and the handler that forwards its
// stderr lines into the bridge log, or "" and nil when debugging is off (the SDK adds no automatic debug file).
func (b *Bridge) cliDebugOptions(tag string) (debugFile string, onStderr func(chunk string)) {
	if !b.deps.Debug {
		return "", nil
	}

	seq := b.nextCLIDebugSeq.Add(1)
	ts := strings.NewReplacer(":", "-", ".", "-").Replace(b.deps.Now().UTC().Format("2006-01-02T15:04:05.000Z"))
	dir := config.CLIDebugLogDir(b.deps.AgentDir)
	_ = os.MkdirAll(dir, logDirMode) // the write below reports the failure
	debugFile = filepath.Join(dir, ts+"-"+tag+"-"+strconv.FormatInt(seq, 10)+".log")
	b.debugf("cli-debug: %s #%d → %s", tag, seq, debugFile)

	return debugFile, func(chunk string) {
		defer b.recoverHandler("cli-stderr")

		for line := range strings.SplitSeq(strings.ReplaceAll(chunk, "\r\n", "\n"), "\n") {
			if line != "" {
				b.debugf("[cli-stderr %s#%d] %s", tag, seq, line)
			}
		}
	}
}

// diagDump writes an unconditional diagnostic entry for "should never happen" paths.
func (b *Bridge) diagDump(label string, data map[string]any) {
	entry := map[string]any{"ts": b.deps.Now().UTC().Format(time.RFC3339Nano), "label": label}
	maps.Copy(entry, data)

	line, err := json.Marshal(entry)
	if err != nil {
		return
	}

	path := config.DiagLogPath(b.deps.AgentDir)
	_ = appendLog(path, append(line, '\n')) // the debug log is best effort

	b.debugf("DIAG: %s (see %s)", label, path)
}

// Modes of the debug and diagnostic logs: they hold prompts and paths, so only the user reads them.
const (
	logDirMode  os.FileMode = 0o700
	logFileMode os.FileMode = 0o600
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

// freshQuery starts a Claude Code process for this call and streams its turn.
func (b *Bridge) freshQuery(ctx context.Context, call *streamCall, unparkedToolResult,
	rewrittenUnderQuery bool,
) *sdk.ModelEventStream {
	r := &freshRun{
		streamCall: call, b: b, unparkedToolResult: unparkedToolResult, rewrittenUnderQuery: rewrittenUnderQuery,
	}

	if failed := r.prepare(ctx); failed != nil {
		return failed
	}

	if failed := r.syncSession(); failed != nil {
		return failed
	}

	return r.launch(ctx)
}

// prepare resolves what the process needs before anything is claimed or reset: the tools, the system prompt append, the
// executable and the environment. A non-nil stream is the failure to return.
func (r *freshRun) prepare(ctx context.Context) *sdk.ModelEventStream {
	b := r.b
	// Resolved first: an unaccountable system prompt fails this query before anything is claimed or reset, leaving no
	// half-built query behind.
	r.tools = resolveMcpTools(r.piContext, b.deps.Config.Provider.EnabledWebTools())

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

	// Always a prompt stream rather than a one-shot prompt: a parked input is what lets steers reach Claude Code's
	// stdin mid-turn.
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
		// would run with no prompt.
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

// importWrite is one record ImportHistory wrote: its uuid, the pi messages it came from, and how many tool calls were
// still open after it.
type importWrite struct {
	uuid    string
	sources []int
	pending int
}

// historyImport is the state of one ImportHistory run.
type historyImport struct {
	session   *ccsession.Session
	messages  []map[string]any
	sanitized map[string]string
	writes    []importWrite
	direct    map[int]bool
	pending   map[string]struct{}
}

// ImportHistory writes messages into session and returns their recording.
func ImportHistory(
	session *ccsession.Session,
	messages []map[string]any,
	custom map[string]string,
	carried []convert.CarriedAttachment,
	results map[string]json.RawMessage,
) (Recording, error) {
	anthropic, sanitized, origins, err := convert.PiMessages(messages, custom, results)
	if err != nil {
		return Recording{}, fmt.Errorf("convert pi messages: %w", err)
	}

	repaired, origin := ccsession.RepairWithOrigin(anthropic)
	placed, _ := convert.PlaceCarriedAttachments(carried, repaired)

	imp := &historyImport{
		session: session, messages: messages, sanitized: sanitized,
		direct: map[int]bool{}, pending: map[string]struct{}{},
	}

	var previousSources []int

	for i, message := range repaired {
		sources := previousSources
		if origin[i] >= 0 {
			sources = imp.sourcesOf(message, origins[origin[i]])
		}

		err = imp.write(message, sources)
		if err != nil {
			return Recording{}, err
		}

		err = imp.placeAttachments(placed, i, sources)
		if err != nil {
			return Recording{}, err
		}

		previousSources = sources
	}

	digests, err := digest.Messages(messages)
	if err != nil {
		return Recording{}, fmt.Errorf("digest pi messages: %w", err)
	}

	recorded := imp.recording(digests)

	err = recorded.Validate()
	if err != nil {
		return Recording{}, err
	}

	return recorded, nil
}

// placeAttachments writes the carried attachments that follow repaired message i.
func (h *historyImport) placeAttachments(placed []ccsession.ImportAttachment, i int, sources []int) error {
	for _, a := range placed {
		if a.AfterIndex != i {
			continue
		}

		err := h.session.AddAttachment(a.Attachment)
		if err != nil {
			return fmt.Errorf("import attachment: %w", err)
		}

		h.emit(sources)
	}

	return nil
}

// emit notes that the record just written came from sources.
func (h *historyImport) emit(sources []int) {
	h.writes = append(h.writes, importWrite{h.session.LastUUID(), sources, len(h.pending)})
}

// sourcesOf returns the pi messages a repaired message was made from, and marks them as written directly.
func (h *historyImport) sourcesOf(message ccsession.Message, candidates []int) []int {
	var sources []int

	for _, index := range candidates {
		pi := h.messages[index]
		if pi["role"] != kindToolResult || h.carriesResult(message, h.sanitized[str(pi["toolCallId"])]) {
			sources = append(sources, index)
		}
	}

	for _, index := range sources {
		h.direct[index] = true
	}

	return sources
}

// carriesResult reports whether message holds the tool result block for id.
func (h *historyImport) carriesResult(message ccsession.Message, id string) bool {
	for _, b := range typed[[]ccsession.Block](message.Content) {
		if blockID, ok := toolResultBlockID(b); ok && blockID == id {
			return true
		}
	}

	return false
}

// write adds one repaired message to the session as the records it needs.
func (h *historyImport) write(message ccsession.Message, sources []int) error {
	if message.Role == kindAssistant {
		blocks := assistantBlocks(message.Content)
		for _, b := range blocks {
			if tu, ok := b.(ccsession.ToolUseBlock); ok {
				h.pending[tu.ID] = struct{}{}
			}
		}

		err := h.session.AddAssistantMessage(blocks, "")
		if err != nil {
			return fmt.Errorf("import assistant message: %w", err)
		}

		h.emit(sources)

		return nil
	}

	if text, ok := message.Content.(string); ok {
		err := h.session.AddUserMessage(text)
		if err != nil {
			return fmt.Errorf("import user message: %w", err)
		}

		h.emit(sources)

		return nil
	}

	return h.writeUserBlocks(typed[[]ccsession.Block](message.Content), sources)
}

// assistantBlocks is an assistant message's content as blocks; a plain string becomes one text block.
func assistantBlocks(content any) []ccsession.Block {
	if text, ok := content.(string); ok {
		return []ccsession.Block{ccsession.TextBlock{Type: kindText, Text: text}}
	}

	return typed[[]ccsession.Block](content)
}

// writeUserBlocks writes a user message's tool results as one record and the rest as another.
func (h *historyImport) writeUserBlocks(blocks []ccsession.Block, sources []int) error {
	var toolResults, rest []ccsession.Block

	for _, b := range blocks {
		if id, ok := toolResultBlockID(b); ok {
			delete(h.pending, id)

			toolResults = append(toolResults, b)
		} else {
			rest = append(rest, b)
		}
	}

	if len(toolResults) > 0 {
		// Verbatim, so a block copied from CC keeps CC's key order.
		err := h.session.AddToolResultBlocks(toolResults)
		if err != nil {
			return fmt.Errorf("import tool results: %w", err)
		}

		h.emit(sources)
	}

	if len(rest) > 0 {
		err := h.session.AddUserMessage(rest)
		if err != nil {
			return fmt.Errorf("import user message: %w", err)
		}

		h.emit(sources)
	}

	return nil
}

// recording names, for each pi message, the record that covers it and whether a cut may follow it.
func (h *historyImport) recording(digests []string) Recording {
	recorded := Recording{Digests: digests, UUIDs: []string{}, Cuttable: []bool{}}
	boundary := -1
	// Repair closes CC's batches with synthetic results, but only a real pi
	// result closes the logical prefix: a later suffix must retain its call.
	piPending := map[string]struct{}{}

	for i := range h.messages {
		updatePendingTools(piPending, h.messages[i])

		for j, w := range h.writes {
			if slices.Contains(w.sources, i) && j > boundary {
				boundary = j
			}
		}

		uuid, cuttable := "", false
		if h.direct[i] && boundary >= 0 {
			uuid = h.writes[boundary].uuid
			cuttable = len(piPending) == 0 && h.writes[boundary].pending == 0 && !h.writesLaterSources(boundary, i)
		}

		recorded.UUIDs = append(recorded.UUIDs, uuid)
		recorded.Cuttable = append(recorded.Cuttable, cuttable)
	}

	return recorded
}

// writesLaterSources reports whether a write up to boundary came from a pi message after index.
func (h *historyImport) writesLaterSources(boundary, index int) bool {
	for _, w := range h.writes[:boundary+1] {
		if slices.ContainsFunc(w.sources, func(source int) bool { return source > index }) {
			return true
		}
	}

	return false
}

func updatePendingTools(pending map[string]struct{}, message map[string]any) {
	switch message["role"] {
	case kindAssistant:
		content := list(message[keyContent])
		if len(content) == 0 {
			return
		}

		for k := range pending {
			delete(pending, k)
		}

		for _, raw := range content {
			if block := obj(raw); block[keyType] == kindToolCall {
				pending[str(block["id"])] = struct{}{}
			}
		}
	case kindToolResult:
		delete(pending, str(message["toolCallId"]))
	default:
		// Other roles open and close no tool call.
	}
}

func toolResultBlockID(b ccsession.Block) (string, bool) {
	switch tr := b.(type) {
	case ccsession.ToolResultBlock:
		return tr.ToolUseID, true
	case ccsession.RawBlock:
		var head struct {
			ID string `json:"tool_use_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
		}

		_ = json.Unmarshal(tr, &head) // malformed input keeps the zero value

		return head.ID, true
	}

	return "", false
}

// Event entry points the extension forwards from PiG (index.ts default export).

// promptOptions are the pi prompt options stashed at before_agent_start.
type promptOptions struct {
	input promptcapture.Input
	// selectedTools is nil when the options named none (every tool counts as selected).
	selectedTools []string
	hasSelected   bool
}

// parsePromptOptions reads systemPromptOptions.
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

func (b *Bridge) recordHostPrompt(host Host, source string) {
	prompt, err := host.SystemPrompt()
	if err != nil {
		b.debugf("%s: cannot read the system prompt: %v", source, err)

		return
	}

	b.recordSystemPrompt(source, prompt, b.stashedPromptOptions())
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

func (b *Bridge) historyRewrittenBy(host Host, event string) {
	id := b.hostSessionID(host, event)
	b.markRebuildForSession(id, event)
	b.forgetSummarySession(id)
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

// Host is what the bridge needs from PiG for one request. It is passed into every entry point per call and never stored
// on Bridge: PiG's sdk.Context is per request, so a stored adapter would go stale and race across concurrent calls.
type Host interface {
	Notify(message, level string)
	SessionID() (string, error)
	Cwd() string
	AgentDir() string
	ConfigDirName() string
	SystemPrompt() (string, error)
	// Mode is PiG's run mode: "tui", "rpc", "json" or "print".
	Mode() string
}

// Deps is everything a Bridge needs that is not per request.
type Deps struct {
	Config        config.Config
	AgentDir      string
	ConfigDirName string
	Spawn         func(context.Context, ccproto.Options, ccproto.Handlers) (ccproto.Client, error)
	Now           func() time.Time
	Debug         bool
}

// Bridge serves many pi sessions from one long-lived process, one goroutine per host request. mu guards every map
// below; values stored in them are copied in and out, never shared.
type Bridge struct {
	deps Deps

	mu sync.Mutex
	// sessions holds one CC-conversation mirror per pi session id (never "").
	sessions map[string]*SessionState
	// loaded are the pi session ids whose persisted state has been read once; memory is authoritative after.
	loaded, known map[string]bool
	// writers maps a CC session id to the exit of the child last writing it.
	writers map[string]<-chan struct{}
	// syncLocks serialise syncSharedSession per pi session id.
	syncLocks map[string]*sync.Mutex
	// historyRewritten holds the pi session ids pi rewrote (compact, tree) since their last query.
	historyRewritten map[string]struct{}
	// webCalls are the web tool calls handed to pi and not handed back yet, by tool use id.
	webMu    sync.Mutex
	webCalls map[string]*webCall
	// contexts are the live queries armStaleContexts marks.
	contexts map[*QueryContext]struct{}
	// cwds maps a pi session id to its working directory.
	cwds map[string]string
	// pendingSummary is the pi session whose compaction summary is about to run.
	pendingSummary string
	// pendingNotices are the startup notices not yet shown.
	pendingNotices []string
	// lastPromptOptions are the pi prompt options stashed at before_agent_start for the later boundaries to reuse.
	lastPromptOptions *promptOptions
	// executable is the resolved Claude Code binary; "" until the first query resolves it.
	executable string
	// resolveMu serialises resolveExecutable; it is never taken under mu.
	resolveMu sync.Mutex

	// captures is the prompt-capture registry, guarded by its own mutex.
	captures    *promptcapture.Captures
	longContext modelpolicy.LongContextSettings
	// fastMode adds fastMode to Claude Code's --settings; /claude fast flips it mid-session.
	fastMode atomic.Bool
	// plan is provider.plan as configured or detected, "" when unknown; the footer shows it.
	plan string

	// queries tracks the goroutines a provider call starts, so a shutdown or a test can wait for them.
	queries sync.WaitGroup
	// resultFallbackHook is a test seam run inside the result fallback's critical section.
	resultFallbackHook func()

	nextCLIDebugSeq atomic.Int64

	// accountDirs maps a pi session id to its Claude config directory (pigpen: accounts.go), guarded by mu.
	accountDirs map[string]string
}

// New returns a Bridge. A nil Deps.Now defaults to time.Now.
func New(d Deps) *Bridge {
	if d.Now == nil {
		d.Now = time.Now
	}

	b := &Bridge{
		deps: d, sessions: map[string]*SessionState{}, loaded: map[string]bool{}, known: map[string]bool{},
		writers: map[string]<-chan struct{}{}, syncLocks: map[string]*sync.Mutex{},
		historyRewritten: map[string]struct{}{}, contexts: map[*QueryContext]struct{}{},
		webCalls: map[string]*webCall{}, cwds: map[string]string{}, longContext: LongContextSettings(d.Config.Provider),
	}
	if p := d.Config.Provider; p != nil && p.FastMode != nil {
		b.fastMode.Store(*p.FastMode)
	}

	if p := d.Config.Provider; p != nil && p.Plan != nil {
		b.plan = *p.Plan
	}

	b.captures = promptcapture.NewCaptures(0, b.debugCaptureMiss)
	b.queueStartupNotices()

	for _, p := range d.Config.Problems {
		b.debugf("%s", p)
	}

	return b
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

// extractIsolatedSummaryPrompt is the lone user message's text, for calls that are not marked one-off and so must match
// the [system, user] compaction shape exactly.
func extractIsolatedSummaryPrompt(messages []map[string]any) (string, error) {
	if len(messages) != 1 || str(messages[0]["role"]) != kindUser {
		roles := make([]string, len(messages))
		for i, m := range messages {
			roles[i] = str(m["role"])
		}

		return "", fmt.Errorf("%w, got %d (%s)", errSummaryMessages, len(messages), strings.Join(roles, ","))
	}

	prompt := extractUserPrompt(messages)
	if prompt == "" {
		return "", errSummaryPrompt
	}

	return prompt, nil
}

// isolatedFailure is the terminal error event of an isolated query.
func isolatedFailure(model map[string]any, message string) map[string]any {
	return map[string]any{
		keyType: kindError, keyReason: kindError, kindError: newAssistantOutput(model, "", kindError, message),
	}
}

// isolatedAborted is the terminal event of an isolated query whose call was cancelled.
func (b *Bridge) isolatedAborted(model map[string]any) map[string]any {
	b.debugf("compact summary: aborted")

	return map[string]any{
		keyType: kindError, keyReason: stopAborted,
		kindError: newAssistantOutput(model, "", stopAborted, errOperationAborted.Error()),
	}
}

// isolatedError is the terminal event for err: aborted when the call was cancelled, the failure otherwise.
func (b *Bridge) isolatedError(ctx context.Context, model map[string]any, err error) map[string]any {
	if ctx.Err() != nil {
		return b.isolatedAborted(model)
	}

	return isolatedFailure(model, err.Error())
}

// isolatedPrompt picks the summarization prompt out of the call's messages.
func isolatedPrompt(messages []map[string]any, options map[string]any) (string, error) {
	// Any one-off summarizer call (cacheRetention "none") may appear in a future pi release, so route on the marker;
	// other calls must match the compaction shape.
	if str(options["cacheRetention"]) != valueNone {
		return extractIsolatedSummaryPrompt(messages)
	}

	prompt := extractUserPrompt(messages)
	if prompt == "" {
		return "", errOneOffPrompt
	}

	return prompt, nil
}

// isolatedOptions builds the process options of an isolated query: one turn, no session, no MCP, the given built-in
// tools.
func (b *Bridge) isolatedOptions(
	exe string, model, piContext, options map[string]any, tag, promptText string, tools, allowedTools []string,
) (opts ccproto.Options, onStderr func(chunk string), err error) {
	// D7: the most recent pending summary stands for the TypeScript's per-signal lookup.
	owner, ok := b.summarySessionFor()
	if !ok {
		owner = str(options["sessionId"])
	}

	cwd := b.sessionCwdFor(owner)
	cliModel := modelpolicy.ClaudeCodeModelID(str(model["id"]), b.longContext)
	effort := effortForReasoning(model, options["reasoning"])
	thinkingOff := thinkingDisabledForReasoning(model, options["reasoning"])
	b.debugf(
		"compact summary: spawn model=%s registeredModel=%v effort=%s thinkingDisabled=%t promptLen=%d",
		cliModel,
		model["id"],
		orDefault(effort),
		thinkingOff,
		len([]rune(promptText)),
	)

	if tools == nil {
		tools = []string{}
	}

	env, err := providerEnv(options)
	if err != nil {
		return ccproto.Options{}, nil, err
	}

	debugFile, onStderr := b.cliDebugOptions(tag)

	return ccproto.Options{
		Owner: b, Executable: exe, Cwd: cwd, Env: env, Model: cliModel, Effort: effort, ThinkingDisabled: thinkingOff,
		MaxTurns: 1, Tools: tools, ToolsSet: true, AllowedTools: allowedTools, SettingSourcesSet: true,
		Skills: []string{}, SystemPrompt: str(piContext["systemPrompt"]), SystemPromptSet: true, StrictMcpConfig: true,
		NoSessionPersistence: true, Settings: map[string]any{"autoMemoryEnabled": false}, DebugFile: debugFile,
	}, onStderr, nil
}

// runIsolatedSummary runs the query and returns its one terminal event.
func (b *Bridge) runIsolatedSummary( //nolint:funlen // port of the reference
	ctx context.Context, host Host, model, piContext, options map[string]any, tag string, tools, allowedTools []string,
) (event map[string]any) {
	defer func() {
		if r := recover(); r != nil {
			b.debugf("isolated: recovered from panic: %v\n%s", r, debug.Stack())
			event = isolatedFailure(model, fmt.Sprintf("%v: %v", errInternal, r))
		}
	}()

	// PiG delivers the summarization prompt folded into a leading system message (issue #106): restore the prompt and
	// tools fields; the prompt still reaches Claude Code as its system prompt.
	piContext = convert.ToBridgeContext(piContext)

	promptText, err := isolatedPrompt(messagesOf(piContext), options)
	if err != nil {
		return isolatedFailure(model, err.Error())
	}

	exe, err := b.resolveExecutable(ctx, host)
	if err != nil {
		return b.isolatedError(ctx, model, err)
	}

	opts, onStderr, err := b.isolatedOptions(exe, model, piContext, options, tag, promptText, tools, allowedTools)
	if err != nil {
		return isolatedFailure(model, err.Error())
	}
	// The process lives no longer than this call, so the call's abort also stops its start-up.
	runCtx, cancelRun := context.WithCancel(ctx)
	defer cancelRun()

	client, err := b.deps.Spawn(runCtx, opts, ccproto.Handlers{OnStderr: onStderr})
	if err != nil {
		return b.isolatedError(ctx, model, fmt.Errorf("start Claude Code: %w", err))
	}

	var writer sync.WaitGroup

	writeErr := make(chan error, 1)

	defer func() {
		closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancel()

		err := client.Close(closeCtx)
		if err != nil {
			b.debugf("isolated: closing Claude Code: %v", err)
		}

		writer.Wait()
	}()

	writer.Go(func() { b.writeIsolatedPrompt(client, promptText, writeErr) })

	reply, early := b.readIsolatedFrames(ctx, client, writeErr, model)
	if early != nil {
		return early
	}

	// ctx and the closed frames can be ready together; the abort wins either way.
	if ctx.Err() != nil {
		return b.isolatedAborted(model)
	}

	return b.isolatedResult(model, reply)
}

// writeIsolatedPrompt sends the prompt to the process and closes its input; a write failure goes to writeErr.
func (b *Bridge) writeIsolatedPrompt(client ccproto.Client, promptText string, writeErr chan<- error) {
	defer b.recoverHandler("isolated writer")

	err := client.WriteUser(userMessage([]any{map[string]any{keyType: kindText, kindText: promptText}}, ""))
	if err != nil {
		writeErr <- fmt.Errorf("write user message: %w", err)

		return
	}

	err = client.EndInput()
	if err != nil {
		b.debugf("isolated: closing Claude Code stdin: %v", err)
	}
}

// isolatedReply is what an isolated query's frames added up to.
type isolatedReply struct {
	assistantText, finalText, errorText string
}

// readIsolatedFrames reads the process's frames until it ends.
func (b *Bridge) readIsolatedFrames( //nolint:gocognit // port of the reference
	ctx context.Context, client ccproto.Client, writeErr <-chan error, model map[string]any,
) (reply isolatedReply, early map[string]any) {
	gotResult := false
	frames := client.Frames()

	for {
		var raw []byte

		select {
		case <-ctx.Done():
			b.killClient(ctx, client)

			return reply, b.isolatedAborted(model)
		case err := <-writeErr:
			return reply, isolatedFailure(model, err.Error())
		case r, open := <-frames:
			if !open {
				err := b.awaitExit(ctx, client)
				if err != nil {
					return reply, isolatedFailure(model, err.Error())
				}

				return reply, nil
			}

			raw = r
		}

		var frame map[string]any

		err := json.Unmarshal(raw, &frame)
		if err != nil {
			b.debugf("isolated: skipping malformed frame: %v", err)

			continue
		}

		switch str(frame[keyType]) {
		case kindAssistant:
			reply.assistantText += assistantFrameText(frame)
		case kindResult:
			if gotResult {
				continue
			}

			gotResult = true

			b.logServedContextWindow("compact summary", frame, model)
			reply.takeResult(frame)
		default:
			// Other frames carry nothing the summary needs.
		}
	}
}

// assistantFrameText is the concatenated text blocks of an assistant frame.
func assistantFrameText(frame map[string]any) string {
	var text strings.Builder

	for _, block := range list(obj(frame[keyMessage])[keyContent]) {
		if bl := obj(block); str(bl[keyType]) == kindText {
			_, _ = text.WriteString(str(bl[kindText]))
		}
	}

	return text.String()
}

// takeResult records the final text or the failure of the result frame.
func (r *isolatedReply) takeResult(frame map[string]any) {
	if failure, failed := resultErrorText(frame); failed {
		r.errorText = failure

		return
	}

	if frame["subtype"] != subtypeOK {
		return
	}

	if r.finalText = str(frame[kindResult]); r.finalText == "" {
		r.finalText = r.assistantText
	}
}

// isolatedResult is the terminal event for a finished isolated query.
func (b *Bridge) isolatedResult(model map[string]any, reply isolatedReply) map[string]any {
	text := reply.finalText
	if text == "" {
		text = reply.assistantText
	}

	errorText := reply.errorText
	if errorText != "" || strings.TrimSpace(text) == "" {
		if errorText == "" {
			errorText = "Claude Code summary returned empty text"
		}

		b.debugf("compact summary: error %s", errorText)

		return isolatedFailure(model, errorText)
	}

	b.debugf("compact summary: done textLen=%d", len([]rune(text)))

	return map[string]any{
		keyType: eventDone, keyReason: stopStop, keyMessage: newAssistantOutput(model, text, stopStop, ""),
	}
}

// mcpToolSet is the pi tools split by how Claude Code reaches them, with the name maps in both directions.
type mcpToolSet struct {
	// served are the pi tools served over MCP.
	served []map[string]any
	// builtin are the Claude Code tools standing for web tools pi lists; never nil.
	builtin []string
	// toSdk maps a pi tool name to the SDK's, toPi the reverse.
	toSdk, toPi map[string]string
}

// resolveMcpTools lists the pi tools to serve over MCP, minus excludeToolName, with the name maps in both directions
// (each under the exact and the lower-cased SDK name, as Claude sometimes lowercases it).
func resolveMcpTools(piContext map[string]any, webTools map[string]string) mcpToolSet {
	set := mcpToolSet{builtin: []string{}, toSdk: map[string]string{}, toPi: map[string]string{}}

	for _, raw := range list(piContext["tools"]) {
		tool := obj(raw)

		name := str(tool[keyName])
		if tool == nil {
			continue
		}

		if cc, ok := webTools[name]; ok {
			set.builtin = append(set.builtin, cc)
			set.toSdk[name] = cc
			set.toSdk[strings.ToLower(name)] = cc
			set.toPi[cc] = name
			set.toPi[strings.ToLower(cc)] = name

			continue
		}

		sdkName := convert.MCPToolPrefix + name

		set.served = append(set.served, tool)
		set.toSdk[name] = sdkName
		set.toSdk[strings.ToLower(name)] = sdkName
		set.toPi[sdkName] = name
		set.toPi[strings.ToLower(sdkName)] = name
	}

	return set
}

// buildMcpServer is the MCP server bridging pi's tools to Claude Code; its tool handlers park on q.
func (b *Bridge) buildMcpServer(tools []map[string]any, q *QueryContext) (*mcptools.Server, error) {
	if len(tools) == 0 {
		//nolint:nilnil // nil means there is nothing to return, and the callers check for it
		return nil, nil
	}

	defs := make([]mcptools.ToolDef, len(tools))
	for i, tool := range tools {
		name := str(tool[keyName])
		defs[i] = mcptools.ToolDef{
			Name: name, Description: str(tool["description"]), InputSchema: obj(tool["parameters"]),
			Handler: b.toolCallHandler(q, name),
		}
	}

	return mcptools.NewServer(convert.MCPServerName, defs)
}

// toolCallHandler is the MCP handler for pi tool toolName.
func (b *Bridge) toolCallHandler(q *QueryContext, toolName string) func(
	ctx context.Context, toolUseID string, args map[string]any,
) (convert.McpResult, error) {
	return func(ctx context.Context, toolUseID string, _ map[string]any) (convert.McpResult, error) {
		q.mu.Lock()
		if result, ok := q.pendingResults[toolUseID]; ok {
			delete(q.pendingResults, toolUseID)
			remaining := len(q.pendingResults)
			q.mu.Unlock()
			b.debugf("mcp handler: %s [%s] → resolved from queue (%d remaining)", toolName, toolUseID, remaining)

			return result, nil
		}

		reply := make(chan convert.McpResult, 1)
		q.pendingToolCalls[toolUseID] = PendingToolCall{ToolName: toolName, reply: reply, Resolve: func(r convert.McpResult) {
			select {
			case reply <- r:
			default:
			}
		}}
		q.mu.Unlock()
		b.debugf("mcp handler: %s [%s] → waiting", toolName, toolUseID)

		select {
		case r := <-reply:
			return r, nil
		case <-ctx.Done():
			// Claude Code cancelled the call, so a result resolved into it now goes nowhere, as in the TypeScript.
			q.mu.Lock()
			if p, ok := q.pendingToolCalls[toolUseID]; ok && p.reply == reply {
				delete(q.pendingToolCalls, toolUseID)
			}
			q.mu.Unlock()

			return convert.McpResult{}, ctx.Err()
		}
	}
}

// queueStartupNotices collects the defaults that silently cost the user something (no Opus 1M on Max).
func (b *Bridge) queueStartupNotices() {
	cfg := b.deps.Config
	if cfg.StartupNoticeShown == "" && (cfg.Provider == nil || cfg.Provider.Plan == nil) {
		b.pendingNotices = append(
			b.pendingNotices, `Are you using a Max plan? You need to set provider.plan to "max" to unlock 1M context in Opus.`,
		)
	}
}

// noticeRuleWidth is the width of the rule that closes the startup notice.
const noticeRuleWidth = 64

// showStartupNoticeOnce shows the pending notices as one message, because consecutive info notifies overwrite each
// other in the TUI.
func (b *Bridge) showStartupNoticeOnce(host Host) {
	if host.Mode() != "tui" {
		return
	}

	b.mu.Lock()
	notices := b.pendingNotices
	b.pendingNotices = nil
	b.mu.Unlock()

	if len(notices) == 0 {
		return
	}

	path := config.GlobalConfigPath(b.deps.AgentDir)

	err := config.MarkStartupNoticeShown(b.deps.AgentDir, b.deps.Now().Format("2006-01-02"))
	if err != nil {
		b.debugf("startup notice: cannot record it as shown: %v", err)
	}
	// The inner reset drops back to the terminal default rather than the host's dim.
	title := "\x1b[33mWelcome to pi-claude-bridge\x1b[39m — settings live in " + path

	lines := []string{title}
	for _, n := range append(notices, "This message only appears once. See README.md for more.") {
		lines = append(lines, "• "+n)
	}

	lines = append(lines, strings.Repeat("─", noticeRuleWidth))
	host.Notify(strings.Join(lines, "\n"), "info")
}

// reportLeaks names whatever a settled session left behind in one greppable line.
func (b *Bridge) reportLeaks(label string) {
	contexts := b.liveContexts()
	pendingCalls, liveStreams := 0, 0

	for _, c := range contexts {
		c.mu.Lock()

		pendingCalls += len(c.pendingToolCalls)
		if c.promptStream != nil {
			liveStreams++
		}
		c.mu.Unlock()
	}

	if len(contexts) == 0 && pendingCalls == 0 && liveStreams == 0 {
		return
	}

	b.debugf(
		"WARNING: %s left state behind — contexts=%d pendingToolCalls=%d promptStreams=%d",
		label,
		len(contexts),
		pendingCalls,
		liveStreams,
	)
}

// Characters of the system prompt shown before and after the offset where a capture miss diverges.
const (
	missContextBefore = 40
	missContextAfter  = 60
)

// debugCaptureMiss logs why a system prompt matched no capture.
func (b *Bridge) debugCaptureMiss(d promptcapture.Diagnostic) {
	if len(d.Matches) == 0 {
		b.debugf(
			"prompt-capture: no match for %d-char system prompt. no known captures to compare against. known keys=0",
			len(d.SystemPrompt),
		)

		return
	}

	first := d.Matches[0]
	at := first.FirstDivergent
	from, to := max(at-missContextBefore, 0), min(at+missContextAfter, len(d.SystemPrompt))
	b.debugf(
		"prompt-capture: no match for %d-char system prompt. "+
			"closest known (%d-char) shares its first %d chars and diverges at offset %d: %q known keys=%d",
		len(d.SystemPrompt), len(first.Key), at, at, d.SystemPrompt[from:to], len(d.Matches),
	)
}

// LongContextSettings reads the plan facts that decide whether a [1m] id is served, for the provider registration and
// the bridge alike.
func LongContextSettings(p *config.ProviderConfig) modelpolicy.LongContextSettings {
	s := modelpolicy.LongContextSettings{Plan: "pro"}
	if p == nil {
		return s
	}

	if p.Plan != nil {
		s.Plan = *p.Plan
	}

	if p.LongContextExtraUsage != nil {
		s.LongContextExtraUsage = *p.LongContextExtraUsage
	}

	s.ForceTwoHundredK = p.ForceTwoHundredK

	return s
}

// DetectPlan asks Claude Code for the subscription behind its login, for when provider.plan is unset.
func DetectPlan(ctx context.Context, p *config.ProviderConfig) (string, error) {
	return DetectPlanIn(ctx, p, "")
}

// DetectPlanIn is DetectPlan for the login in configDir, an account profile's Claude config directory (pigpen).
func DetectPlanIn(ctx context.Context, p *config.ProviderConfig, configDir string) (string, error) {
	configured := ""
	if p != nil && p.PathToClaudeCodeExecutable != nil {
		configured = *p.PathToClaudeCodeExecutable
	}

	exe, err := ccproto.ResolveExecutable(configured)
	if err != nil {
		return "", err
	}

	sub, err := ccproto.SubscriptionTypeIn(ctx, exe, configDir)
	switch sub {
	case "pro", effortMax, "ultra", "team", "enterprise":
		return sub, err
	}

	return "", err
}

// SetFastMode turns Claude Code's fast mode on or off from the next turn on; each turn spawns a fresh Claude Code, so a
// live query keeps the mode it started with.
func (b *Bridge) SetFastMode(on bool) {
	b.fastMode.Store(on)
}

// FastMode reports whether the next turn asks Claude Code for fast mode.
func (b *Bridge) FastMode() bool { return b.fastMode.Load() }

// applyFastMode opts settings into fast mode.
func (b *Bridge) applyFastMode(settings map[string]any) {
	if b.fastMode.Load() {
		settings["fastMode"] = true
	}
}

// applyPromptCacheTTL passes provider.promptCacheTtl to Claude Code (setting added in 2.1.242).
func (b *Bridge) applyPromptCacheTTL(settings map[string]any) {
	if ttl := PromptCacheTTL(b.deps.Config.Provider); ttl != "" {
		settings["promptCacheTtl"] = ttl
	}
}

// PromptCacheTTL is the valid provider.promptCacheTtl, or "" when unset or invalid.
func PromptCacheTTL(p *config.ProviderConfig) string {
	if p == nil || p.PromptCacheTTL == nil {
		return ""
	}

	switch *p.PromptCacheTTL {
	case "1h", "5m":
		return *p.PromptCacheTTL
	}

	return ""
}

// reasoningToEffort maps a pi reasoning level to a Claude Code effort level, "" for an unknown level.
func reasoningToEffort(level string) string {
	switch level {
	case "minimal", effortLow:
		return effortLow
	case effortMedium:
		return effortMedium
	case effortHigh:
		return effortHigh
	case "xhigh", effortMax:
		return effortMax
	default:
		return ""
	}
}

// validEffort reports whether Claude Code accepts effort as a level.
func validEffort(effort string) bool {
	switch effort {
	case effortLow, effortMedium, effortHigh, "xhigh", effortMax:
		return true
	default:
		return false
	}
}

// effortForReasoning prefers the model's own thinkingLevelMap (per-model overrides, e.g. routing xhigh to xhigh where
// the generic table maps it to max); the table covers models without one and the levels a map leaves unnamed.
func thinkingDisabledForReasoning(model map[string]any, reasoning any) bool {
	if str(reasoning) != "" {
		return false
	}

	if !typed[bool](model["reasoning"]) {
		return false
	}

	off, present := obj(model["thinkingLevelMap"])["off"]

	return !present || off != nil
}

func effortForReasoning(model map[string]any, reasoning any) string {
	level := str(reasoning)
	if level == "" {
		return ""
	}

	mapped, present := obj(model["thinkingLevelMap"])[level]
	if !present {
		return reasoningToEffort(level)
	}

	if effort, ok := mapped.(string); ok && validEffort(effort) {
		return effort
	}

	return ""
}

// extractUserPrompt is the current user turn as text.
func extractUserPrompt(messages []map[string]any) string {
	turn := messages[turnStart(messages):]
	if len(turn) == 0 {
		return ""
	}

	var parts []string

	for _, m := range turn {
		text, isString := m[keyContent].(string)
		if !isString {
			text = convert.MessageContentToText(m[keyContent])
		}

		if text != "" {
			parts = append(parts, text)
		}
	}

	return strings.Join(parts, "\n")
}

// extractUserPromptBlocks is the current user turn as content blocks, or nil when it has no image (the caller falls
// back to the text prompt).
func (b *Bridge) extractUserPromptBlocks(messages []map[string]any) ([]any, error) {
	turn := messages[turnStart(messages):]
	if len(turn) == 0 {
		return nil, nil
	}

	hasImage := false
	blocks := []any{}

	for _, m := range turn {
		content, err := userContentBlocks(m[keyContent])
		if err != nil {
			return nil, err
		}

		for _, raw := range content {
			block, isImage := b.promptBlock(obj(raw))
			if block == nil {
				continue
			}

			hasImage = hasImage || isImage

			blocks = append(blocks, block)
		}
	}

	types := make([]string, len(blocks))
	for i, blk := range blocks {
		types[i] = str(obj(blk)[keyType])
	}

	b.debugf(
		"extractUserPromptBlocks: %d msgs in turn, %d blocks, types=%s", len(turn), len(blocks), strings.Join(types, ","),
	)

	if !hasImage {
		return nil, nil
	}

	return blocks, nil
}

// steerBlocks is the trailing user turn as content blocks, nil when there is none.
func (b *Bridge) steerBlocks(messages []map[string]any) ([]any, error) {
	blocks, err := b.extractUserPromptBlocks(messages)
	if err != nil || blocks != nil {
		return blocks, err
	}

	if text := extractUserPrompt(messages); text != "" {
		return []any{map[string]any{keyType: kindText, kindText: text}}, nil
	}

	return nil, nil
}

// userContentBlocks normalises a user message's content, a string or a block array, to blocks.
func userContentBlocks(content any) ([]any, error) {
	switch c := content.(type) {
	case string:
		return []any{map[string]any{keyType: kindText, kindText: c}}, nil
	case []any:
		return c, nil
	default:
		// Off-type content violates the contract: fail rather than degrade, and name the shape, since the cause is
		// almost always another extension.
		return nil, fmt.Errorf("%w, got %T — likely a malformed message from another extension", errPromptContent, content)
	}
}

// promptBlock converts one content block to the SDK's, nil when it carries nothing to send.
func (b *Bridge) promptBlock(block map[string]any) (converted map[string]any, isImage bool) {
	switch block[keyType] {
	case kindText:
		text := str(block[kindText])
		if text == "" {
			return nil, false
		}

		return map[string]any{keyType: kindText, kindText: text}, false
	case "image":
		data, mime := str(block["data"]), str(block["mimeType"])
		if data == "" || mime == "" {
			b.debugf("image block missing data or mimeType, skipping")

			return nil, false
		}

		b.debugf("image block: mimeType=%s, data length=%d", mime, len(data))

		return map[string]any{
			keyType: "image", "source": map[string]any{keyType: "base64", "media_type": mime, "data": data},
		}, true
	default:
		return nil, false
	}
}

// claudeMdExcludes keeps Claude Code from loading instruction files pi already forwards.
var claudeMdExcludes = []string{"**/CLAUDE.md", "**/AGENTS.md", "**/.claude/rules/**"} //nolint:gochecknoglobals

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

// errorStream is a stream that fails its turn with message.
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

// StreamSimple is the provider entry point.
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

	// Compaction, branch-summary and bug-report calls use cacheRetention "none".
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

	// --- Orphaned tool result (e.g. the user aborted a tool call) --- The query is gone but pi still delivered the
	// result: end the turn so pi waits for the next real user message.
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

	// A fresh request replaces a parked query of this same pi session.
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

// findParkedQuery finds the parked query this call's tool results answer.
func (b *Bridge) findParkedQuery(ctx context.Context, call *streamCall) parkedCall {
	var parked parkedCall

	if len(b.liveContexts()) > 0 {
		parked.results, _ = convert.ExtractAllToolResults(call.messages)
		if len(parked.results) > 0 {
			parked.query = b.contextForToolResults(parked.results, call.piSessionID)
		}
	}

	// The staleness mark is per pi session: a subagent's compaction must not discard the parent's parked query, and
	// vice versa.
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
	// Web tool results are Claude Code's own: nothing to deliver.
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
	// (deliverToolResults), while the provider still returns its stream synchronously.
	b.queries.Go(func() {
		defer b.recoverHandler("deliverToolResults")

		b.deliverToolResults(
			context.WithoutCancel(ctx), call.host, resultCtx, allResults, steer, nonSystem(call.messages),
		)
	})

	return call.stream
}

// completeQuery is the normal end of a query: record what the turn emitted, commit the recording, save it once the
// child exits, then finish the stream.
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
	// Completion waits for the save, so a failed one ends the turn with it.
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
var sessionStorageVars = []string{"CLAUDE_CONFIG_DIR", "HOME", "USERPROFILE"} //nolint:gochecknoglobals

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
// older than the supported minimum.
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

// PendingToolCall is an MCP handler parked until pi delivers the tool's result.
type PendingToolCall struct {
	ToolName string
	Resolve  func(convert.McpResult)
	// reply identifies the handler call that registered the entry.
	reply chan convert.McpResult
}

// rateLimitRejection is the last rejection seen on a query: Claude Code sends it just before the failure it caused.
type rateLimitRejection struct {
	RateLimitType string
	ResetsAt      *float64
}

// QueryContext is all per-query and per-turn mutable state (query-state.ts QueryContext). Reentrant queries each get
// their own.
//
// Locking: every field is guarded by mu except
//   - historyStale, guarded by Bridge.mu (markRebuildForSession sets it while it
//     walks Bridge.contexts);
//   - piSessionID, set before the context is registered in Bridge.contexts and
//     read-only afterwards, so Bridge.mu readers need no further lock.
type QueryContext struct {
	mu sync.Mutex

	// Query-scoped.
	activeQuery     ccproto.Client
	currentPiStream *sdk.ModelEventStream
	// model is the model the query started with (the TypeScript's consumeQuery model): usage cost and the served-window
	// log use it, though a later call continuing the query can carry another one.
	model map[string]any
	// customToolNameToPi maps the SDK's tool names to pi's for this query.
	customToolNameToPi map[string]string
	// completedStreams are the streams that got their terminal event (markStreamComplete).
	completedStreams map[*sdk.ModelEventStream]struct{}
	// heldRateLimit is the latest rate_limit_event not yet reported; CC sends it after message_stop, so it waits for
	// the next call's stream.
	heldRateLimit    *RateLimitInfo
	pendingToolCalls map[string]PendingToolCall
	pendingResults   map[string]convert.McpResult
	// turnToolCallIDs are the tool_use ids emitted this turn; they route a delivered result to the owning query.
	turnToolCallIDs []string
	// promptStream is how steers reach CC mid-turn.
	promptStream *PromptStream
	// pendingSteerUUIDs are steers written or awaiting a write, not yet incorporated into a turn, oldest first: CC runs
	// queued input in order.
	pendingSteerUUIDs []string

	// piToolInMessage are the API message ids that hold a pi tool call, and
	// hiddenWebCalls the verdict per web tool_use id: true keeps the call inside Claude Code (piToolNameLocked).
	piToolInMessage map[string]bool
	hiddenWebCalls  map[string]bool
	// hold is closed to wake the frame loop waiting in holdForPi; nil while none waits.
	hold chan struct{}
	// recording is this query's live coverage of pi's history.
	recording *LiveRecording
	// assistantSteps are the complete SDK blocks keyed by API message id; they survive resetTurnState and late echoes
	// after the tool-call stream has ended.
	assistantSteps         map[string]*assistantStep
	lastAssistantMessageID string
	turnAssistantIDs       []string
	turnEmissionRecorded   bool
	// turnOpener is the input that opens CC's next turn: the query's prompt, then after each result the oldest steer
	// still pending. Cleared by that turn's first output.
	turnOpener string
	sawResult  bool
	// commitRecording captures this query's progress into the session mirror before it is killed, discarded or
	// completed; nil until the query has started.
	commitRecording func(dirty bool)
	// bindRunSignal binds a later run's cancellation to this query; ctx is nil-safe (the TypeScript signal may be
	// undefined).
	bindRunSignal func(ctx context.Context, runStream *sdk.ModelEventStream)
	// abort ends the query as an abort does; nil until the query has started.
	abort func()
	// rateLimitRejection is nil when none was seen.
	rateLimitRejection *rateLimitRejection
	// lastRateLimitWarnStep is the highest 5% utilization bucket notified; nil until one was.
	lastRateLimitWarnStep      *int
	lastRateLimitWarnThreshold *float64
	piSessionID                string
	historyStale               bool // guarded by Bridge.mu, see above
	// abandoned: discardRewrittenQuery killed this query; its end must not touch the session or the stream its
	// replacement owns.
	abandoned bool

	// Per-turn (reset together by resetTurnState).
	turnOutput          map[string]any
	turnStarted         bool
	turnSawStreamEvent  bool
	turnSawToolCall     bool
	turnStreamMessageID string
	turnStreamOpen      bool
	// turnStreamBlockStart is len(turnBlocks) at message_start.
	turnStreamBlockStart int
	// turnFallbackMessageID is the API message id of the non-streaming fallback being delivered from `assistant`
	// messages, one block per message, all under this id.
	turnFallbackMessageID string
}

// assistantStep is one API message's completed blocks, as the SDK echoed them (index.ts AssistantStep).
type assistantStep struct {
	content []any
	uuid    string
	seen    map[string]bool
	emitted *emittedStep
}

// emittedStep is the assistant message pi was given, shared by the API messages that made it up.
type emittedStep struct {
	digest   string
	index    int
	template map[string]any
	ids      []string
}

func newQueryContext() *QueryContext {
	q := &QueryContext{
		pendingToolCalls: map[string]PendingToolCall{}, pendingResults: map[string]convert.McpResult{},
		assistantSteps: map[string]*assistantStep{}, piToolInMessage: map[string]bool{},
		hiddenWebCalls: map[string]bool{},
	}
	q.recording, _ = NewLiveRecording(nil, nil)

	return q
}

// isAbandoned reports whether discardRewrittenQuery killed c's query.
func (q *QueryContext) isAbandoned() bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	return q.abandoned
}

// addPendingSteer and removePendingSteer keep the queued steers in write order.
func (q *QueryContext) addPendingSteer(uuid string) {
	q.pendingSteerUUIDs = append(q.pendingSteerUUIDs, uuid)
}

func (q *QueryContext) removePendingSteer(uuid string) bool {
	for i, u := range q.pendingSteerUUIDs {
		if u == uuid {
			q.pendingSteerUUIDs = append(q.pendingSteerUUIDs[:i:i], q.pendingSteerUUIDs[i+1:]...)

			return true
		}
	}

	return false
}

// releasePendingToolCalls answers every parked MCP handler with reason and drops the turn's queued results.
func (q *QueryContext) releasePendingToolCalls(reason string) {
	q.mu.Lock()
	pending := q.pendingToolCalls
	q.pendingToolCalls = map[string]PendingToolCall{}
	q.pendingResults = map[string]convert.McpResult{}
	q.mu.Unlock()

	for _, p := range pending {
		p.Resolve(convert.McpResult{Content: convert.McpContent{{keyType: kindText, kindText: reason}}})
	}
}

// resetTurnState starts a fresh turn.
func (q *QueryContext) resetTurnState(model map[string]any) {
	q.mu.Lock()
	defer q.mu.Unlock()

	q.turnOutput = newAssistantOutput(model, "", stopStop, "")
	q.turnStarted = false
	q.turnSawStreamEvent = false
	q.turnSawToolCall = false
	q.turnStreamMessageID = ""
	q.turnStreamOpen = false
	q.turnStreamBlockStart = 0
	q.turnFallbackMessageID = ""
	q.lastAssistantMessageID = ""
	q.turnAssistantIDs = nil
	q.turnEmissionRecorded = false
}

// newAssistantOutput is an assistant message for model with zeroed usage (index.ts newAssistantOutput): a non-empty
// text becomes its one text block, a non-empty errorMessage is set.
func newAssistantOutput(model map[string]any, text, stopReason, errorMessage string) map[string]any {
	content := []any{}
	if text != "" {
		content = []any{map[string]any{keyType: kindText, kindText: text}}
	}

	out := map[string]any{
		"role":     kindAssistant,
		keyContent: content,
		"api":      model["api"],
		"provider": model["provider"],
		keyModel:   model["id"],
		"usage": map[string]any{
			keyInput: 0, keyOutput: 0, keyCacheRead: 0, keyCacheWrite: 0, "totalTokens": 0,
			"cost": map[string]any{keyInput: 0, keyOutput: 0, keyCacheRead: 0, keyCacheWrite: 0, "total": 0},
		},
		"stopReason": stopReason,
		"timestamp":  time.Now().UnixMilli(),
	}
	if errorMessage != "" {
		out["errorMessage"] = errorMessage
	}

	return out
}

var errPromptStreamClosed = errors.New("prompt stream closed")

type promptItem struct {
	msg     ccproto.UserMessage
	ack     chan error // buffered 1, settled once
	settled bool
}

// PromptStream is the long-lived input queue feeding Claude Code's stdin (prompt-stream.ts).
type PromptStream struct {
	mu       sync.Mutex
	queue    []*promptItem
	inflight *promptItem // handed out by Next, not yet acked
	wake     chan struct{}
	done     bool
	failure  error
}

func newPromptStream() *PromptStream {
	return &PromptStream{wake: make(chan struct{}, 1)}
}

// settle resolves an item's ack once; callers hold p.mu.
func (it *promptItem) settle(err error) {
	if it.settled {
		return
	}

	it.settled = true
	it.ack <- err
}

// Push enqueues msg and waits until the writer is done with it.
func (p *PromptStream) Push(ctx context.Context, msg ccproto.UserMessage) error {
	p.mu.Lock()
	if p.failure != nil {
		err := p.failure
		p.mu.Unlock()

		return err
	}

	if p.done {
		p.mu.Unlock()

		return errPromptStreamClosed
	}

	it := &promptItem{msg: msg, ack: make(chan error, 1)}
	p.queue = append(p.queue, it)
	p.mu.Unlock()
	p.kick()

	select {
	case err := <-it.ack:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Next hands the writer the next message, first acking the previous one.
func (p *PromptStream) Next(ctx context.Context) (ccproto.UserMessage, bool) {
	p.mu.Lock()
	if p.inflight != nil {
		// A cancelled ctx means the writer is abandoning, not finishing, the message.
		if ctx.Err() != nil {
			p.inflight.settle(errPromptStreamClosed)
		} else {
			p.inflight.settle(nil)
		}

		p.inflight = nil
	}

	for {
		if p.failure != nil {
			p.done = true
			p.mu.Unlock()

			return ccproto.UserMessage{}, false
		}

		if ctx.Err() != nil {
			p.closeLocked()
			p.mu.Unlock()

			return ccproto.UserMessage{}, false
		}

		if len(p.queue) > 0 {
			it := p.queue[0]
			p.queue = p.queue[1:]
			p.inflight = it
			p.mu.Unlock()

			return it.msg, true
		}

		if p.done {
			p.mu.Unlock()

			return ccproto.UserMessage{}, false
		}
		p.mu.Unlock()

		select {
		case <-p.wake:
		case <-ctx.Done():
		}

		p.mu.Lock()
	}
}

// End closes the input: queued messages still drain, then Next returns false.
func (p *PromptStream) End() {
	p.mu.Lock()
	p.done = true
	p.mu.Unlock()
	p.kick()
}

// Fail abandons the input, rejecting every queued and in-flight ack.
func (p *PromptStream) Fail(err error) {
	if err == nil {
		err = errPromptStream
	}

	p.mu.Lock()
	if p.failure != nil {
		p.mu.Unlock()

		return
	}

	p.failure = err
	for _, it := range p.queue {
		it.settle(err)
	}

	p.queue = nil
	if p.inflight != nil {
		p.inflight.settle(err)
	}
	p.mu.Unlock()
	p.kick()
}

func (p *PromptStream) kick() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

// closeLocked marks the stream closed and rejects what nothing will drain.
func (p *PromptStream) closeLocked() {
	p.done = true
	for _, it := range p.queue {
		it.settle(errPromptStreamClosed)
	}

	p.queue = nil
}

// userMessage builds a user frame.
func userMessage(content any, priority string) ccproto.UserMessage {
	return ccproto.UserMessage{Content: content, Priority: priority}
}

// newRunBinder returns the binder for q.bindRunSignal and the unbind that ends it.
func (b *Bridge) newRunBinder(
	owner context.Context, q *QueryContext, onAbort func(),
) (bind func(ctx context.Context, runStream *sdk.ModelEventStream), unbind func()) {
	// bind runs on the provider-call goroutine, unbind at teardown.
	var (
		mu   sync.Mutex
		stop func() bool
	)

	closed := false
	stopLocked := func() {
		if stop != nil {
			stop()
			stop = nil
		}
	}
	unbind = func() {
		mu.Lock()
		defer mu.Unlock()

		closed = true

		stopLocked()
	}
	bind = func(ctx context.Context, runStream *sdk.ModelEventStream) {
		onRunAbort := func() {
			q.mu.Lock()
			_, ended := q.completedStreams[runStream]
			q.mu.Unlock()

			if !ended {
				onAbort()
			}
		}

		mu.Lock()
		stopLocked()

		if closed || ctx == nil || ctx == owner {
			mu.Unlock()

			return
		}

		if ctx.Err() == nil {
			stop = context.AfterFunc(ctx, onRunAbort)
			mu.Unlock()

			return
		}
		mu.Unlock()
		onRunAbort()
	}

	return bind, unbind
}

// drainForAbort settles everything that would otherwise be left awaiting a subprocess about to be killed: an in-flight
// prompt-stream Push would hang forever and take tool-result delivery with it.
func (b *Bridge) drainForAbort(q *QueryContext) {
	q.mu.Lock()
	ps := q.promptStream
	q.mu.Unlock()

	if ps != nil {
		ps.Fail(errOperationAborted)
	}

	q.releasePendingToolCalls(errOperationAborted.Error())
	b.endWebCalls(q, errOperationAborted.Error())
}

// discardRewrittenQuery drops a Claude Code query parked at a tool boundary whose conversation pi has since rewritten
// or replaced (/compact, tree navigation, a history edit, a fresh prompt from the same session; issue #101).
func (b *Bridge) discardRewrittenQuery(ctx context.Context, q *QueryContext, reason string) {
	q.mu.Lock()
	commit := q.commitRecording
	q.mu.Unlock()

	if commit != nil {
		commit(true)
	}

	q.mu.Lock()
	discarded := q.activeQuery
	q.activeQuery = nil
	q.abandoned = true
	q.turnToolCallIDs = []string{}
	ps := q.promptStream
	q.promptStream = nil
	q.releaseHoldLocked()
	q.mu.Unlock()

	b.mu.Lock()
	// Leaving the routing set stops this result coming straight back here.
	delete(b.contexts, q)

	if q.piSessionID != "" {
		delete(b.historyRewritten, q.piSessionID)
	}
	b.mu.Unlock()

	if ps != nil {
		ps.Fail(errConversationEdit)
	}
	// Settle the parked handlers before killing the CLI: one left awaiting a dead subprocess never settles.
	q.releasePendingToolCalls(reason)
	b.endWebCalls(q, reason)
	b.killClient(ctx, discarded)
	q.mu.Lock()
	if q.currentPiStream != nil && q.turnOutput != nil {
		q.turnOutput["stopReason"] = kindError
		q.turnOutput["errorMessage"] = "Conversation replaced"
		q.endStreamLocked(map[string]any{keyType: kindError, keyReason: kindError, kindError: deepCopy(q.turnOutput)})
	}
	q.mu.Unlock()
	b.debugf("provider: discarded parked query; its recorded prefix remains available for a fork")
}

func newUUID() string {
	var u [16]byte

	_, _ = rand.Read(u[:]) // crypto/rand.Read never returns an error
	u[uuidVersionByte] = u[uuidVersionByte]&uuidVersionMask | uuidVersion4
	u[uuidVariantByte] = u[uuidVariantByte]&uuidVariantMask | uuidVariantRFC4122
	h := hex.EncodeToString(u[:])

	return h[:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:]
}

// Bit masks that keep the free bits of the UUID version and variant bytes.
const (
	uuidVersionMask = 0x0f
	uuidVariantMask = 0x3f
)

func (b *Bridge) registerContext(q *QueryContext) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.contexts[q] = struct{}{}
}

func (b *Bridge) unregisterContext(q *QueryContext) {
	b.mu.Lock()
	defer b.mu.Unlock()

	delete(b.contexts, q)
}

// contextForToolResults finds the parked query of this pi session that a turn's results answer, by the tool call ids it
// parked, queued or emitted.
func (b *Bridge) contextForToolResults(results []convert.McpResult, piSessionID string) *QueryContext {
	b.mu.Lock()

	live := make([]*QueryContext, 0, len(b.contexts))
	for c := range b.contexts {
		if c.piSessionID == piSessionID {
			live = append(live, c)
		}
	}
	b.mu.Unlock()

	for _, r := range results {
		id := r.ToolCallID
		if id == "" {
			continue
		}

		for _, c := range live {
			if c.ownsToolCall(id) {
				return c
			}
		}
	}

	return nil
}

func (q *QueryContext) ownsToolCall(id string) bool {
	q.mu.Lock()
	defer q.mu.Unlock()

	if _, ok := q.pendingToolCalls[id]; ok {
		return true
	}

	if _, ok := q.pendingResults[id]; ok {
		return true
	}

	return slices.Contains(q.turnToolCallIDs, id)
}

// pumpPrompt is the writer goroutine: it moves the prompt stream's messages to Claude Code's stdin and closes stdin
// when the stream ends. A write error fails the stream so every in-flight Push settles.
func (b *Bridge) pumpPrompt(ctx context.Context, client ccproto.Client, ps *PromptStream) {
	for {
		msg, ok := ps.Next(ctx)
		if !ok {
			break
		}

		err := client.WriteUser(msg)
		if err != nil {
			b.debugf("provider: write to Claude Code stdin failed: %v", err)
			ps.Fail(fmt.Errorf("write user message: %w", err))
		}
	}

	err := client.EndInput()
	if err != nil {
		b.debugf("provider: closing Claude Code stdin: %v", err)
	}
}

// runConsume runs a query to its end on the calling goroutine (start it with go): the writer goroutine, the frame loop,
// the failure or abort outcome, then the teardown that releases every parked handler.
func (b *Bridge) runConsume(
	ctx context.Context, host Host, q *QueryContext, client ccproto.Client, complete func(consumeResult),
) {
	q.mu.Lock()
	ps := q.promptStream
	q.mu.Unlock()

	pumpDone := make(chan struct{})
	go func() {
		defer close(pumpDone)
		defer b.recoverHandler("pumpPrompt")

		if ps != nil {
			b.pumpPrompt(ctx, client, ps)
		}
	}()

	func() {
		defer func() {
			if r := recover(); r != nil {
				b.debugf("provider: recovered from panic: %v\n%s", r, debug.Stack())
				b.failQuery(q, fmt.Errorf("%w: %v", errInternal, r))
			}
		}()

		res := b.consumeQuery(ctx, host, q, client)
		b.debugf(
			"provider: consumeQuery completed, stopReason=%v, aborted=%t", b.turnField(q, "stopReason"), ctx.Err() != nil,
		)

		switch {
		case res.Abandoned:
			b.debugf("provider: discarded query completed, leaving session and stream to its replacement")
		case ctx.Err() != nil:
			b.finishAborted(q)
		case res.Failure != nil:
			b.failQuery(q, res.Failure)
		case complete != nil:
			complete(res)
		default:
		}
	}()

	b.teardownQuery(ctx, q, client, ps)
	<-pumpDone
}

func (b *Bridge) turnField(q *QueryContext, key string) any {
	q.mu.Lock()
	defer q.mu.Unlock()

	return q.turnOutput[key]
}

// finishAborted ends an aborted query; its final snapshot was committed by the abort itself.
func (b *Bridge) finishAborted(q *QueryContext) {
	b.debugf("provider: abort detected")
	q.mu.Lock()
	defer q.mu.Unlock()

	q.heldRateLimit = nil
	if q.currentPiStream == nil || q.turnOutput == nil {
		return
	}

	q.turnOutput["stopReason"] = stopAborted
	q.turnOutput["errorMessage"] = errOperationAborted.Error()
	q.endStreamLocked(map[string]any{keyType: kindError, keyReason: stopAborted, kindError: deepCopy(q.turnOutput)})
}

// failQuery ends a failed query with exactly one error event on the open stream, after committing its progress dirty:
// the next turn compares content and keeps what still matches.
func (b *Bridge) failQuery(q *QueryContext, failure error) {
	b.debugf("provider: query error, error=%v", failure)
	q.mu.Lock()
	commit := q.commitRecording
	q.mu.Unlock()

	if commit != nil {
		commit(true)
	}

	q.mu.Lock()

	ps := q.promptStream
	if q.turnOutput != nil && q.currentPiStream != nil {
		q.turnOutput["stopReason"] = kindError
		// Prefer the cause consumeQuery recorded off the result itself.
		if q.turnOutput["errorMessage"] == nil {
			q.turnOutput["errorMessage"] = failure.Error()
		}
	}
	q.mu.Unlock()

	if ps != nil {
		ps.Fail(failure)
	}

	q.mu.Lock()
	defer q.mu.Unlock()

	if q.currentPiStream != nil && q.turnOutput != nil {
		q.endStreamLocked(map[string]any{keyType: kindError, keyReason: kindError, kindError: deepCopy(q.turnOutput)})
	}
}

// teardownQuery settles whatever the dead subprocess would leave awaiting: the prompt stream's acks, the parked
// handlers, the routing entry; then it closes the client. A later query that claimed q keeps what it claimed.
func (b *Bridge) teardownQuery(ctx context.Context, q *QueryContext, client ccproto.Client, ps *PromptStream) {
	if ps != nil {
		ps.Fail(errQueryEnded)
	}

	q.mu.Lock()
	if q.promptStream == ps {
		q.promptStream = nil
	}

	own := q.activeQuery == client || q.activeQuery == nil
	if own {
		q.activeQuery = nil
	}
	q.mu.Unlock()

	if own {
		q.releasePendingToolCalls("Query ended")
		b.endWebCalls(q, "Claude Code ended before the web tool returned")
		b.unregisterContext(q)
	}

	closeCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
	defer cancel()

	err := client.Close(closeCtx)
	if err != nil {
		b.debugf("provider: closing Claude Code: %v", err)
	}
}

// killClient stops the subprocess, outliving ctx so a cancelled call still kills it: interrupt asks the CLI to stop
// gracefully and close kills it; both are needed, interrupt alone lets the current API call finish.
func (b *Bridge) killClient(ctx context.Context, client ccproto.Client) {
	if client == nil {
		return
	}

	go func() {
		defer b.recoverHandler("killClient interrupt")

		killCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancel()

		_, _ = client.Interrupt(killCtx) // the query may have ended already
	}()
	go func() {
		defer b.recoverHandler("killClient close")

		killCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), closeTimeout)
		defer cancel()

		_ = client.Close(killCtx) // nothing to do if close fails during teardown
	}()
}

const rateLimitHeaderPrefix = "anthropic-ratelimit-unified"

// windowAbbreviation is Claude Code's own window-name → header-abbreviation table; an unknown name stands for itself.
func windowAbbreviation(name string) string {
	switch name {
	case windowFiveHour:
		return "5h"
	case windowSevenDay:
		return "7d"
	case "seven_day_overage_included":
		return "7d_oi"
	default:
		return name
	}
}

// UsageWindow is one unified rate-limit window. Nil fields were absent.
type UsageWindow struct {
	Utilization *float64
	ResetsAt    *float64
}

// RateLimitInfo is the rate_limit_event payload (rate-limit.ts RateLimitInfo plus the utilization and
// surpassedThreshold the consume loop reads, index.ts:1569).
type RateLimitInfo struct {
	Status             string
	ResetsAt           *float64
	RateLimitType      string
	OverageStatus      string
	OverageResetsAt    *float64
	Utilization        *float64
	SurpassedThreshold *float64
	// IsUsingOverage: the plan limit is hit but Extra Usage is serving (and billing) requests.
	IsUsingOverage bool
	UnifiedWindows map[string]*UsageWindow
}

// formatHeaderNumber renders a number as JavaScript's String(n) does for the magnitudes Claude Code sends (no exponent
// form).
func formatHeaderNumber(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

// rateLimitHeaders rebuilds the unified headers Claude Code can supply (rate-limit.ts rateLimitResponse; the status is
// always 200 there, so it is not returned).
func rateLimitHeaders(info RateLimitInfo) map[string]string {
	headers := map[string]string{}
	set := func(name, value string, present bool) {
		if present {
			headers[rateLimitHeaderPrefix+"-"+name] = value
		}
	}
	setNumber := func(name string, n *float64) {
		if n != nil {
			set(name, formatHeaderNumber(*n), true)
		}
	}

	set("status", info.Status, info.Status != "")
	setNumber("reset", info.ResetsAt)
	set("representative-claim", info.RateLimitType, info.RateLimitType != "")
	set("overage-status", info.OverageStatus, info.OverageStatus != "")
	setNumber("overage-reset", info.OverageResetsAt)

	for name, window := range info.UnifiedWindows {
		if window == nil {
			continue
		}

		abbreviation := windowAbbreviation(name)

		setNumber(abbreviation+"-utilization", window.Utilization)
		setNumber(abbreviation+"-reset", window.ResetsAt)
	}

	return headers
}

// resultErrorText is the failure text for an SDK result frame, or ok=false when it succeeded (index.ts
// resultErrorText).
func resultErrorText(frame map[string]any) (text string, ok bool) {
	subtype, hasSubtype := frame["subtype"].(string)
	if subtype == subtypeOK {
		if !typed[bool](frame["is_error"]) {
			return "", false
		}

		if result := str(frame[kindResult]); result != "" {
			return result, true
		}

		return "Claude Code reported an error", true
	}

	if errs := list(frame["errors"]); len(errs) > 0 {
		parts := make([]string, len(errs))
		for i, e := range errs {
			parts[i] = fmt.Sprint(e) // errors is string[] in the SDK; JavaScript's String() differs only for other types
		}

		return strings.Join(parts, "\n"), true
	}

	if s, isString := frame[kindError].(string); isString {
		return s, true
	}

	if !hasSubtype {
		subtype = "unknown result"
	}

	return "Claude Code failed: " + subtype, true
}

// formatResetTime is the en-US rendering of JavaScript's toLocaleTimeString() in local time.
func formatResetTime(resetsAt float64) string {
	return time.Unix(int64(resetsAt), 0).Format("3:04:05 PM")
}

// describeRateLimitFailure names a failure as a rate limit when a rejection preceded it (index.ts
// describeRateLimitFailure).
func describeRateLimitFailure(rej rateLimitRejection, failure string) string {
	kind := ""
	if rej.RateLimitType != "" {
		kind = " (" + rej.RateLimitType + ")"
	}

	resets := ""
	if rej.ResetsAt != nil && *rej.ResetsAt != 0 {
		resets = " — resets " + formatResetTime(*rej.ResetsAt)
	}

	return "Claude quota exceeded — rate limit" + kind + resets + ": " + failure
}

// reportHeldRateLimit takes the held event of the call that owns the open stream and clears it.
func (b *Bridge) reportHeldRateLimit(q *QueryContext) {
	q.mu.Lock()

	info := q.heldRateLimit
	if info == nil || q.currentPiStream == nil {
		q.mu.Unlock()

		return
	}

	q.heldRateLimit = nil
	q.mu.Unlock()

	headers, err := json.Marshal(rateLimitHeaders(*info))
	if err != nil {
		b.debugf("rate limit: headers unmarshalable: %v", err)

		return
	}

	b.debugf("rate limit: headers %s", headers)
}

// handleRateLimitEvent is the consume loop's reaction to a rate_limit_event frame (index.ts:1550-1582): hold and report
// the event, then notify the user and keep the dedupe bookkeeping.
func (b *Bridge) handleRateLimitEvent(ctx context.Context, host Host, q *QueryContext, info RateLimitInfo) {
	b.publishRateLimit(host, info)

	q.mu.Lock()
	q.heldRateLimit = &info
	q.mu.Unlock()
	b.reportHeldRateLimit(q)

	q.mu.Lock()
	notice := rateLimitNoticeLocked(q, info)
	q.mu.Unlock()

	if notice != "" && host != nil { // the TypeScript's piUI?.notify
		host.Notify(notice, "warning")
	}

	q.mu.Lock()
	client := q.activeQuery
	q.mu.Unlock()
	b.refreshUsage(ctx, host, client, info.UnifiedWindows)
}

// rateLimitNoticeLocked updates the dedupe bookkeeping for one event and returns the notice to show, "" for none.
func rateLimitNoticeLocked(q *QueryContext, info RateLimitInfo) string {
	switch info.Status {
	case "rejected":
		// Held so the failure Claude Code sends next can be named as a rate limit.
		q.rateLimitRejection = &rateLimitRejection{RateLimitType: info.RateLimitType, ResetsAt: info.ResetsAt}
		// The notice supersedes warnings; re-arm so the next window's warnings fire.
		q.lastRateLimitWarnStep, q.lastRateLimitWarnThreshold = nil, nil

		return rejectedNotice(info)
	case "allowed":
		// Back under the threshold (window reset): re-arm the warning dedupe.
		q.lastRateLimitWarnStep, q.lastRateLimitWarnThreshold = nil, nil
	case "allowed_warning":
		return warningNoticeLocked(q, info)
	default:
		// Other statuses carry no notice.
	}

	return ""
}

// rejectedNotice names the limit that was reached and when it resets.
func rejectedNotice(info RateLimitInfo) string {
	resetsAt := valueUnknown
	if info.ResetsAt != nil && *info.ResetsAt != 0 {
		resetsAt = formatResetTime(*info.ResetsAt)
	}

	kind := info.RateLimitType
	if kind == "" {
		kind = valueUnknown
	}

	if !info.IsUsingOverage {
		return fmt.Sprintf("Claude subscription rate limit reached (%s) — resets at %s", kind, resetsAt)
	}

	// The plan limit is hit but Extra Usage is serving (and billing) requests.
	until := ""
	if resetsAt != valueUnknown {
		until = " until " + resetsAt
	}

	return fmt.Sprintf(
		"Claude subscription rate limit reached (%s) — requests are now billed to Extra Usage%s", kind, until,
	)
}

// warningNoticeLocked returns the warning for a rising utilization, "" when it was already announced.
func warningNoticeLocked(q *QueryContext, info RateLimitInfo) string {
	// utilization is a fraction (0..1).
	utilization := 0.0
	if info.Utilization != nil {
		utilization = *info.Utilization
	}

	percent := roundPercent(utilization)
	step := percent / warningStepPercent

	rose := q.lastRateLimitWarnStep == nil || step > *q.lastRateLimitWarnStep
	if !rose && sameFloat(info.SurpassedThreshold, q.lastRateLimitWarnThreshold) {
		return ""
	}

	q.lastRateLimitWarnStep = &step
	q.lastRateLimitWarnThreshold = info.SurpassedThreshold

	return fmt.Sprintf("Claude rate limit warning: %d%% used (%s)", percent, info.RateLimitType)
}

// Rate-limit warnings repeat only when utilization rises into a new step of this many percent.
const warningStepPercent = 5

// roundPercent turns a 0..1 fraction into whole percent as JavaScript's Math.round does.
func roundPercent(fraction float64) int {
	return int(math.Floor(fraction*percentScale + roundHalf))
}

// roundHalf is added before flooring to round half up.
const roundHalf = 0.5

// usageTimeout bounds the live CLI's answer to a /usage query.
const usageTimeout = 15 * time.Second

// refreshUsage asks the live Claude Code for its /usage (get_usage) and publishes the plan's usage as the quota event.
func (b *Bridge) refreshUsage(
	ctx context.Context, host Host, client ccproto.Client, windows map[string]*UsageWindow,
) {
	if _, ok := host.(UsagePublisher); !ok {
		return
	}

	fromWindows := func() {
		if snap, ok := UsageFromWindows(windows, b.currentPlan(), b.deps.Now()); ok {
			b.publishUsage(host, snap)
		}
	}
	if client == nil {
		fromWindows()

		return
	}

	b.queries.Go(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), usageTimeout)
		defer cancel()

		reply, err := client.Usage(ctx)
		if err == nil {
			if snap, ok := UsageFromReply(reply, b.currentPlan(), b.deps.Now()); ok {
				b.publishUsage(host, snap)

				return
			}
		}

		b.debugf("usage: get_usage unusable (%v), publishing the event's windows", err)
		fromWindows()
	})
}

// usageWindow is one keyed limit of a get_usage reply; utilization is a percentage.
type usageWindow struct {
	DisplayName string    `json:"display_name"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Utilization float64   `json:"utilization"`
	ResetsAt    time.Time `json:"resets_at"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

// usageReply is the part of a get_usage reply the quota reads.
type usageReply struct {
	RateLimits *usageRateLimits `json:"rate_limits"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

// usageRateLimits holds the keyed windows of a get_usage reply.
type usageRateLimits struct {
	FiveHour    *usageWindow  `json:"five_hour"`    //nolint:tagliatelle // wire format of the Claude Code CLI
	SevenDay    *usageWindow  `json:"seven_day"`    //nolint:tagliatelle // wire format of the Claude Code CLI
	ModelScoped []usageWindow `json:"model_scoped"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

func sameFloat(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

// RateLimitChannel is the PiG event-bus channel each rate_limit_event is published on, so footers and quota extensions
// can read the plan's usage.
const RateLimitChannel = "claude-bridge:rate-limit"

// Publisher is the optional Host surface for the event bus.
type Publisher interface {
	Publish(channel string, data any) error
}

// publishRateLimit sends the event's headers and fields to other extensions.
func (b *Bridge) publishRateLimit(host Host, info RateLimitInfo) {
	pub, ok := host.(Publisher)
	if !ok {
		return
	}

	windows := map[string]any{}

	for name, w := range info.UnifiedWindows {
		if w == nil {
			continue
		}

		window := map[string]any{}
		if w.Utilization != nil {
			window["utilization"] = *w.Utilization
		}

		if w.ResetsAt != nil {
			window["resetsAt"] = *w.ResetsAt
		}

		windows[name] = window
	}

	payload := map[string]any{
		"headers": rateLimitHeaders(info), "status": info.Status, "rateLimitType": info.RateLimitType,
		"isUsingOverage": info.IsUsingOverage, "windows": windows,
	}
	if info.Utilization != nil {
		payload["utilization"] = *info.Utilization
	}

	if info.ResetsAt != nil {
		payload["resetsAt"] = *info.ResetsAt
	}

	err := pub.Publish(RateLimitChannel, payload)
	if err != nil {
		b.debugf("publish %s: %v", RateLimitChannel, err)
	}
}

// parseRateLimitInfo reads a rate_limit_event's rate_limit_info.
func parseRateLimitInfo(m map[string]any) RateLimitInfo {
	num := func(v any) *float64 {
		if f, ok := v.(float64); ok {
			return &f
		}

		return nil
	}

	info := RateLimitInfo{
		Status: str(m["status"]), ResetsAt: num(m["resetsAt"]), RateLimitType: str(m["rateLimitType"]),
		OverageStatus: str(m["overageStatus"]), OverageResetsAt: num(m["overageResetsAt"]),
		Utilization: num(m["utilization"]), SurpassedThreshold: num(m["surpassedThreshold"]),
	}

	info.IsUsingOverage = typed[bool](m["isUsingOverage"])
	if windows := obj(m["unifiedWindows"]); windows != nil {
		info.UnifiedWindows = map[string]*UsageWindow{}

		for name, raw := range windows {
			if w := obj(raw); w != nil {
				info.UnifiedWindows[name] = &UsageWindow{Utilization: num(w["utilization"]), ResetsAt: num(w["resetsAt"])}
			} else {
				info.UnifiedWindows[name] = nil
			}
		}
	}

	return info
}

// Port of pi-claude-bridge src/session-sync.ts and the recording half of src/session-transcript.ts: the content
// coverage shared by imports and live queries.

// Recording is, per pi message of a Claude Code session, its digest, the uuid of the record that covers it ("" when
// none does) and whether the session can be cut right after it.
type Recording struct {
	Digests  []string
	UUIDs    []string
	Cuttable []bool
}

// ErrInvalidRecording is a recording that breaks the slot invariants; persisted state rejects only this.
var ErrInvalidRecording = errors.New("invalid session recording")

// Validate checks the slot invariants.
func (r Recording) Validate() error {
	if r.Digests == nil || r.UUIDs == nil || r.Cuttable == nil || len(r.Digests) != len(r.UUIDs) || len(r.Digests) != len(
		r.Cuttable,
	) {
		return fmt.Errorf("%w: arrays must be present and aligned", ErrInvalidRecording)
	}

	for i := range r.Digests {
		if r.UUIDs[i] == "" && r.Cuttable[i] {
			return fmt.Errorf("%w: slot %d", ErrInvalidRecording, i)
		}
	}

	return nil
}

func emptyRecording() Recording {
	return Recording{Digests: []string{}, UUIDs: []string{}, Cuttable: []bool{}}
}

// Copy returns a detached copy; a zero Recording copies as an empty one.
func (r Recording) Copy() Recording {
	if r.Digests == nil && r.UUIDs == nil && r.Cuttable == nil {
		return emptyRecording()
	}

	return Recording{
		Digests: append([]string{}, r.Digests...), UUIDs: append([]string{}, r.UUIDs...),
		Cuttable: append([]bool{}, r.Cuttable...),
	}
}

// Prefix is the first count slots.
func (r Recording) Prefix(count int) Recording {
	return Recording{
		Digests: append([]string{}, r.Digests[:count]...), UUIDs: append([]string{}, r.UUIDs[:count]...),
		Cuttable: append([]bool{}, r.Cuttable[:count]...),
	}
}

func (r Recording) append(sum, uuid string, cuttable bool) Recording {
	return Recording{
		Digests: append(r.Digests, sum), UUIDs: append(r.UUIDs, uuid), Cuttable: append(r.Cuttable, cuttable),
	}
}

// Comparison is how pi's history relates to a recording.
type Comparison struct {
	CommonPrefix, CutCount int
	Equal                  bool
}

// CompareHistory finds the common prefix of priors and the recording, and the last cut at or before it.
func CompareHistory(priors []string, recorded Recording) Comparison {
	c := Comparison{}
	for c.CommonPrefix < len(priors) && c.CommonPrefix < len(
		recorded.Digests,
	) && priors[c.CommonPrefix] == recorded.Digests[c.CommonPrefix] {
		c.CommonPrefix++
	}

	c.CutCount = c.CommonPrefix
	for c.CutCount > 0 && !recorded.Cuttable[c.CutCount-1] {
		c.CutCount--
	}

	c.Equal = c.CommonPrefix == len(priors) && c.CommonPrefix == len(recorded.Digests)

	return c
}

// ResolveRecordingCut resolves the cut after the first count slots of recorded in the transcript.
func ResolveRecordingCut(records []ccsession.Record, recorded Recording, count int) (ccsession.Cut, error) {
	err := recorded.Validate()
	if err != nil {
		return ccsession.Cut{}, err
	}

	if count == 0 || count > len(recorded.Digests) || !recorded.Cuttable[count-1] {
		return ccsession.Cut{}, fmt.Errorf("%w %d", errSessionCut, count)
	}

	index, err := lastAnchorIndex(records, recorded.UUIDs[:count])
	if err != nil {
		return ccsession.Cut{}, err
	}

	cut, err := ccsession.ResolveCut(records, records[index].UUID)
	if err != nil {
		return ccsession.Cut{}, fmt.Errorf("resolve session cut: %w", err)
	}
	// A later anchor absent from the file (a torn final append) cannot be inside the cut.
	for _, uuid := range recorded.UUIDs[count:] {
		if uuid == "" {
			continue
		}

		if i := ccsession.FindBoundary(records, uuid); i >= 0 && i <= cut.Index {
			return ccsession.Cut{}, fmt.Errorf("%w at %s", errCutLaterContent, uuid)
		}
	}

	return cut, nil
}

// lastAnchorIndex is the position in records of the latest anchor among uuids ("" marks a slot with none).
func lastAnchorIndex(records []ccsession.Record, uuids []string) (int, error) {
	index := -1

	for _, uuid := range uuids {
		if uuid == "" {
			continue
		}

		i := ccsession.FindBoundary(records, uuid)
		if i < 0 {
			return 0, fmt.Errorf("session boundary %s is %w", uuid, errBoundaryAbsent)
		}

		index = max(index, i)
	}

	if index < 0 {
		return 0, errNullBoundary
	}

	return index, nil
}

// RecordedToolResults is the block Claude Code recorded for each tool result pi still holds unchanged (its digest is in
// recordedDigests), by pi tool call id.
func RecordedToolResults(
	records []ccsession.Record, recordedDigests []string, messages []map[string]any,
) (map[string]json.RawMessage, error) {
	byID := ccsession.ToolResultBlocks(records)

	unchanged := map[string]bool{}
	for _, d := range recordedDigests {
		unchanged[d] = true
	}

	ids := map[string]string{}
	results := map[string]json.RawMessage{}

	for _, m := range messages {
		if m["role"] != kindToolResult {
			continue
		}

		d, err := digest.Message(m)
		if err != nil {
			return nil, err
		}

		if !unchanged[d] {
			continue
		}

		piID := str(m["toolCallId"])

		id, ok := ids[piID]
		if !ok {
			id = convert.SanitizeToolID(piID)
			ids[piID] = id
		}

		if block, ok := byID[id]; ok {
			results[piID] = block
		}
	}

	return results, nil
}

// --- live recording ---

type liveSlot struct {
	digest      string
	uuid        string
	toolCalls   []string
	resultID    string
	assistant   bool
	nonCuttable bool
	resetTools  bool
}

type steerBinding struct {
	index int
	slot  *liveSlot
}

type steerReceipt struct {
	first    int
	bound    []steerBinding
	overlaps bool
	unsafe   bool
	steering bool
}

// LiveRecording extends a recording as a live query acknowledges pi content.
type LiveRecording struct {
	mu       sync.Mutex
	recorded Recording
	slots    map[int]*liveSlot
	steers   map[string]*steerReceipt
	progress int
	// duplicated: CC consumed a second copy of pi content, so its file holds a record no pi slot represents.
	duplicated   bool
	resultUUIDs  map[string]string
	outstanding  map[string]struct{}
	nextIndex    int
	previousUUID string
	hasPrevious  bool
}

// NewLiveRecording starts from recorded (nil for an empty one) over messages, the pi history it covers, whose pending
// tool calls carry into the live part.
func NewLiveRecording(recorded *Recording, messages []map[string]any) (*LiveRecording, error) {
	l := &LiveRecording{
		slots: map[int]*liveSlot{}, steers: map[string]*steerReceipt{}, resultUUIDs: map[string]string{},
		outstanding: map[string]struct{}{},
	}
	if recorded == nil {
		l.recorded = emptyRecording()
	} else {
		err := recorded.Validate()
		if err != nil {
			return nil, err
		}

		l.recorded = recorded.Copy()
	}

	l.nextIndex = len(l.recorded.Digests)
	for i := 0; i < l.nextIndex && i < len(messages); i++ {
		updatePendingTools(l.outstanding, messages[i])
	}

	return l, nil
}

// Recorded is a copy of the acknowledged prefix.
func (l *LiveRecording) Recorded() Recording {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.recorded.Copy()
}

// HasProgress reports whether a complete assistant step was recorded.
func (l *LiveRecording) HasProgress() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.progress > 0
}

// HasGaps reports pi content Claude Code holds that no recorded slot represents.
func (l *LiveRecording) HasGaps() bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.duplicated || l.nextIndex > len(l.recorded.Digests)
}

// Gap records an unrecordable live message (an emitted assistant with no SDK id).
func (l *LiveRecording) Gap() {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.nextIndex++
}

// AssistantObserved marks every pending steer unsafe to cut at: a later-turn steer follows output pi merges into its
// next assistant, and cutting at that steer would keep the unrepresented earlier output twice.
func (l *LiveRecording) AssistantObserved() {
	l.mu.Lock()
	defer l.mu.Unlock()

	for _, s := range l.steers {
		if s.steering {
			s.unsafe = true
		}
	}
}

// Divergence is where pi's live history first leaves this recording: Index when Diverged, Duplicate when CC holds a
// record no pi slot represents, neither while the history still continues it. Live equality includes pending slots.
type Divergence struct {
	Diverged  bool
	Index     int
	Duplicate bool
}

// Divergence compares messages, pi's live history, with the recording.
func (l *LiveRecording) Divergence(messages []map[string]any) (Divergence, error) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if l.duplicated {
		return Divergence{Duplicate: true}, nil
	}

	for i := range l.nextIndex {
		d := ""
		if i < len(l.recorded.Digests) {
			d = l.recorded.Digests[i]
		} else if s, ok := l.slots[i]; ok {
			d = s.digest
		}

		if d == "" || i >= len(messages) {
			return Divergence{Diverged: true, Index: i}, nil
		}

		message := messages[i]

		got, err := digest.Message(message)
		if err != nil {
			return Divergence{}, fmt.Errorf("digest live message %d: %w", i, err)
		}

		if got != d {
			return Divergence{Diverged: true, Index: i}, nil
		}
	}

	return Divergence{}, nil
}

// Users binds a receipt (the prompt or a steer written under uuid) to the exact user slots it delivered from start on.
func (l *LiveRecording) Users( //nolint:revive // reference shape
	messages []map[string]any, start int, uuid string, acknowledged bool, steering bool,
) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	receipt := &steerReceipt{first: len(messages), steering: steering}
	for i := start; i < len(messages); i++ {
		if messages[i]["role"] != kindUser {
			continue
		}

		err := l.bindUserLocked(receipt, messages[i], i)
		if err != nil {
			return err
		}
	}

	if len(messages) > l.nextIndex {
		l.nextIndex = len(messages)
	}

	l.steers[uuid] = receipt
	if acknowledged {
		l.acknowledgeLocked(uuid)
	} else {
		l.flush()
	}

	return nil
}

// Acknowledge records a receipt CC took into a turn.
func (l *LiveRecording) Acknowledge(uuid string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()

	return l.acknowledgeLocked(uuid)
}

// Assistant takes the next slot for an emitted assistant step; uuid may be "" until CompleteAssistant names it.
func (l *LiveRecording) Assistant(sum string, toolCalls []string, uuid string, resetTools bool) int {
	l.mu.Lock()
	defer l.mu.Unlock()

	index := l.nextIndex
	l.nextIndex++
	l.slots[index] = &liveSlot{
		digest: sum, uuid: uuid, toolCalls: append([]string{}, toolCalls...), assistant: true, resetTools: resetTools,
	}
	l.flush()

	return index
}

// CompleteAssistant names the record covering the assistant slot at index.
func (l *LiveRecording) CompleteAssistant(index int, uuid string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	if s, ok := l.slots[index]; ok {
		s.uuid = uuid
	}

	l.flush()
}

// Results registers the tool results pi delivered, at their pi positions.
func (l *LiveRecording) Results(messages []map[string]any) error {
	l.mu.Lock()
	defer l.mu.Unlock()

	for i := len(l.recorded.Digests); i < len(messages); i++ {
		m := messages[i]
		if m["role"] != kindToolResult {
			continue
		}

		if _, ok := l.slots[i]; ok {
			continue
		}

		d, err := digest.Message(m)
		if err != nil {
			return err
		}

		id := str(m["toolCallId"])
		l.slots[i] = &liveSlot{digest: d, uuid: l.resultUUIDs[id], resultID: id}
	}

	if len(messages) > l.nextIndex {
		l.nextIndex = len(messages)
	}

	l.flush()

	return nil
}

// Result names the record CC wrote for tool call id.
func (l *LiveRecording) Result(id, uuid string) {
	l.mu.Lock()
	defer l.mu.Unlock()

	l.resultUUIDs[id] = uuid
	for _, s := range l.slots {
		if s.resultID == id {
			s.uuid = uuid
		}
	}

	l.flush()
}

// flush moves the contiguous acknowledged slots into the recording. The caller holds l.mu.
func (l *LiveRecording) flush() {
	for !l.duplicated {
		i := len(l.recorded.Digests)

		s, ok := l.slots[i]
		if !ok || s.uuid == "" {
			return
		}

		l.appendSlotLocked(i, s)
		delete(l.slots, i)
	}
}

// appendSlotLocked adds the acknowledged slot s, the next of the recording at index i. The caller holds l.mu.
func (l *LiveRecording) appendSlotLocked(i int, s *liveSlot) {
	if s.resetTools {
		clear(l.outstanding)
	}

	for _, id := range s.toolCalls {
		l.outstanding[id] = struct{}{}
	}

	if s.resultID != "" {
		delete(l.outstanding, s.resultID)
	}
	// Each live slot stores its own anchor.
	if i > 0 && l.hasPrevious && l.previousUUID == s.uuid {
		l.recorded.Cuttable[i-1] = false
	}

	cuttable := len(l.outstanding) == 0 && !s.nonCuttable
	l.recorded = l.recorded.append(s.digest, s.uuid, cuttable)

	l.previousUUID, l.hasPrevious = s.uuid, true
	if s.assistant {
		l.progress++
	}
}

// bindUserLocked binds the user message at index i to receipt. The caller holds l.mu.
func (l *LiveRecording) bindUserLocked(receipt *steerReceipt, message map[string]any, i int) error {
	receipt.first = min(receipt.first, i)

	d, err := digest.Message(message)
	if err != nil {
		return fmt.Errorf("digest user message %d: %w", i, err)
	}

	existing := l.slots[i]

	switch {
	case i < len(l.recorded.Digests) || (existing != nil && (existing.digest != d || existing.uuid != "")):
		receipt.overlaps = true
	case existing != nil:
		receipt.bound = append(receipt.bound, steerBinding{i, existing})
	default:
		slot := &liveSlot{digest: d}
		l.slots[i] = slot
		receipt.bound = append(receipt.bound, steerBinding{i, slot})
	}

	return nil
}

// duplicate marks the cuts from first on unsafe: CC consumed a second copy of pi content. The caller holds l.mu.
func (l *LiveRecording) duplicate(first int) {
	l.duplicated = true
	for i := first; i < len(l.recorded.Cuttable); i++ {
		l.recorded.Cuttable[i] = false
	}
}

// acknowledgeLocked records a receipt CC took into a turn. The caller holds l.mu.
func (l *LiveRecording) acknowledgeLocked(uuid string) bool {
	receipt, ok := l.steers[uuid]
	if !ok {
		return false
	}

	delete(l.steers, uuid)

	if receipt.overlaps {
		l.duplicate(receipt.first)
	}

	for _, b := range receipt.bound {
		if l.slots[b.index] != b.slot || b.slot.uuid != "" {
			l.duplicate(receipt.first)

			continue
		}

		b.slot.uuid = uuid
		b.slot.nonCuttable = receipt.unsafe
	}

	l.flush()

	return true
}

// The recording taps of index.ts (tapRecording, incorporate, recordAssistantEmission, completeAssistantRecording): what
// a live query learns from Claude Code's frames about which pi messages its session file now covers.

// topLevel reports whether frame has parent_tool_use_id present and null: a frame of the main conversation, not of a
// Claude Code subagent.
func topLevel(frame map[string]any) bool {
	v, present := frame["parent_tool_use_id"]

	return present && v == nil
}

// incorporate records that CC took the input written under uuid into a turn, and drops it from the steers that keep
// stdin open.
func (b *Bridge) incorporate(q *QueryContext, uuid string) bool {
	recorded := q.recording.Acknowledge(uuid)
	q.mu.Lock()
	removed := q.removePendingSteer(uuid)
	q.mu.Unlock()

	return removed || recorded
}

// tapRecording runs on every frame, before the UI gate: echoes after a tool boundary still belong to the emitted step,
// not to whatever stream is currently attached.
func (b *Bridge) tapRecording(q *QueryContext, frame map[string]any) {
	typ := str(frame[keyType])
	msg := obj(frame[keyMessage])
	synthetic := msg[keyModel] == modelSynthetic

	if observesAssistant(frame, typ, synthetic) {
		q.recording.AssistantObserved()
		b.incorporateTurnOpener(q)
	}

	if typ == kindResult {
		q.mu.Lock()
		q.sawResult = true

		q.turnOpener = ""
		if len(q.pendingSteerUUIDs) > 0 {
			q.turnOpener = q.pendingSteerUUIDs[0]
		}
		q.mu.Unlock()
	}

	if uuid := str(frame["uuid"]); typ == kindUser && topLevel(frame) && uuid != "" {
		b.tapUserFrame(q, frame, msg, uuid)
	}

	if typ != kindAssistant || !topLevel(frame) || synthetic || typed[bool](frame[stopAborted]) {
		return
	}

	b.tapAssistantMessage(q, frame, msg)
}

// observesAssistant reports whether frame is the first sign of assistant output: a top-level, non-synthetic assistant
// message or the start or delta of a content block.
func observesAssistant(frame map[string]any, typ string, synthetic bool) bool {
	if !topLevel(frame) {
		return false
	}

	if typ == kindAssistant {
		return !synthetic
	}

	eventType := str(obj(frame["event"])[keyType])

	return typ == kindStreamEvent && (eventType == "content_block_start" || eventType == "content_block_delta")
}

// incorporateTurnOpener acknowledges the turn's opening input.
func (b *Bridge) incorporateTurnOpener(q *QueryContext) {
	q.mu.Lock()
	opener := q.turnOpener
	q.turnOpener = ""
	q.mu.Unlock()

	if opener != "" && b.incorporate(q, opener) {
		b.debugf("recording: turn opener %s was never replayed; its first output acknowledges it", opener)
	}
}

// tapUserFrame acknowledges a replayed user message and names the record of each tool result it carries.
func (b *Bridge) tapUserFrame(q *QueryContext, frame, msg map[string]any, uuid string) {
	if typed[bool](frame["isReplay"]) {
		b.incorporate(q, uuid)
	}

	for _, raw := range list(msg[keyContent]) {
		if block := obj(raw); block[keyType] == "tool_result" {
			q.recording.Result(str(block["tool_use_id"]), uuid)
		}
	}
}

// tapAssistantMessage folds a completed assistant message's blocks into its step and checks the step's coverage.
func (b *Bridge) tapAssistantMessage(q *QueryContext, frame, msg map[string]any) {
	id := str(msg["id"])

	q.mu.Lock()
	defer q.mu.Unlock()

	step := q.assistantStepLocked(id)

	uuid := str(frame["uuid"])
	if step.seen[uuid] {
		return
	}

	step.seen[uuid] = true
	if step.emitted == nil {
		q.lastAssistantMessageID = id
	}

	for _, raw := range list(msg[keyContent]) {
		if block, ok := q.stepBlockLocked(id, obj(raw)); ok {
			step.content = append(step.content, block)
		}
	}

	step.uuid = uuid
	b.completeAssistantRecordingLocked(q, step)
}

// stepBlockLocked converts a completed SDK block to the block pi was given, ok false for kinds it never sees.
func (q *QueryContext) stepBlockLocked(id string, block map[string]any) (converted map[string]any, ok bool) {
	switch block[keyType] {
	case kindText:
		text := str(block[kindText])

		return map[string]any{keyType: kindText, kindText: text}, text != ""
	case kindThinking:
		return map[string]any{
			keyType: kindThinking, kindThinking: block[kindThinking], keyThinkingSignature: block["signature"],
		}, true
	case kindToolUse:
		name, named := q.piToolNameLocked(id, block)
		if !named {
			return nil, false
		}

		return map[string]any{
			keyType: kindToolCall, "id": block["id"], keyName: name, keyArguments: mapToolArgs(name, obj(block[keyInput])),
		}, true
	default:
		return nil, false
	}
}

// assistantStepLocked returns the step for an API message id, creating it. The caller holds q.mu.
func (q *QueryContext) assistantStepLocked(id string) *assistantStep {
	step := q.assistantSteps[id]
	if step == nil {
		step = &assistantStep{seen: map[string]bool{}}
		q.assistantSteps[id] = step
	}

	return step
}

// finishedToolArgsLocked is the input Claude Code's completed tool_use carries (the input it runs and records, e.g. "5"
// converted for an integer param), nil when the finished block has not arrived. The caller holds q.mu.
func (q *QueryContext) finishedToolArgsLocked(id string) map[string]any {
	step := q.assistantSteps[q.turnStreamMessageID]
	if step == nil {
		return nil
	}

	for _, raw := range step.content {
		if block := obj(raw); block[keyType] == kindToolCall && str(block["id"]) == id {
			return obj(deepCopy(block[keyArguments]))
		}
	}

	return nil
}

// recordAssistantEmissionLocked snapshots the assistant message pi is given at done.
func (b *Bridge) recordAssistantEmissionLocked(q *QueryContext) {
	out := q.turnOutput
	if out == nil || out["stopReason"] == kindError || out["stopReason"] == stopAborted || q.turnEmissionRecorded {
		return
	}

	q.turnEmissionRecorded = true

	id := q.turnStreamMessageID
	if id == "" {
		id = q.lastAssistantMessageID
	}

	if id == "" {
		q.recording.Gap()
		b.debugf("recording gap: emitted assistant has no completed SDK message id")

		return
	}

	step := q.assistantStepLocked(id)
	if step.emitted == nil && !b.emitStepLocked(q, step, out, id) {
		return
	}

	b.completeAssistantRecordingLocked(q, step)
}

// emitStepLocked records what pi was given for an API message and links every message the turn was made of to it.
func (b *Bridge) emitStepLocked(q *QueryContext, step *assistantStep, out map[string]any, id string) bool {
	d, err := digest.Message(out)
	if err != nil {
		q.recording.Gap()
		b.debugf("recording gap: emitted assistant cannot be digested: %v", err)

		return false
	}

	content := q.blocksLocked()
	toolCalls := q.toolCallIDsLocked()

	ids := append([]string{}, q.turnAssistantIDs...)
	if len(ids) == 0 {
		ids = []string{id}
	}

	template := map[string]any{}
	maps.Copy(template, out)

	template[keyContent] = []any{}

	step.emitted = &emittedStep{
		digest: d, index: q.recording.Assistant(d, toolCalls, "", len(content) > 0), template: template, ids: ids,
	}
	for _, apiID := range ids {
		if part := q.assistantSteps[apiID]; part != nil {
			part.emitted = step.emitted
		}
	}

	return true
}

// completeAssistantRecordingLocked names the record covering an emitted step once every API message it was made of has
// echoed and their blocks add up to what pi was given. The caller holds q.mu.
func (b *Bridge) completeAssistantRecordingLocked(q *QueryContext, step *assistantStep) {
	e := step.emitted
	if e == nil {
		return
	}

	var content []any

	lastUUID := ""

	for i, apiID := range e.ids {
		part := q.assistantSteps[apiID]
		if part == nil || part.uuid == "" {
			b.debugf(
				"recording gap: emitted assistant is not fully covered by completed SDK messages (%s)", strings.Join(e.ids, ","),
			)

			return
		}

		content = append(content, part.content...)
		if i == len(e.ids)-1 {
			lastUUID = part.uuid
		}
	}

	whole := map[string]any{}
	maps.Copy(whole, e.template)

	if content == nil {
		content = []any{}
	}

	whole[keyContent] = content

	d, err := digest.Message(whole)
	if err != nil || d != e.digest {
		b.debugf(
			"recording gap: emitted assistant is not fully covered by completed SDK messages (%s)", strings.Join(e.ids, ","),
		)

		return
	}

	q.recording.CompleteAssistant(e.index, lastUUID)
}

// rememberSessionCwd records the cwd of a pi session.
func (b *Bridge) rememberSessionCwd(piSessionID, cwd string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.cwds[piSessionID] = cwd
}

func (b *Bridge) forgetSessionCwd(piSessionID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	delete(b.cwds, piSessionID)
}

// sessionCwdFor is the remembered cwd, else the process cwd.
func (b *Bridge) sessionCwdFor(piSessionID string) string {
	b.mu.Lock()
	cwd, ok := b.cwds[piSessionID]
	b.mu.Unlock()

	if ok && piSessionID != "" {
		return cwd
	}

	wd, _ := os.Getwd()

	return wd
}

// rememberSummarySession marks the pi session whose compaction summary runs next.
func (b *Bridge) rememberSummarySession(piSessionID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.pendingSummary = piSessionID
}

// summarySessionFor returns the pending summary session without clearing it: pi makes several summary calls per
// operation (compaction makes two).
func (b *Bridge) summarySessionFor() (string, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	return b.pendingSummary, b.pendingSummary != ""
}

// forgetSummarySession ends piSessionID's summary operation.
func (b *Bridge) forgetSummarySession(piSessionID string) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.pendingSummary == piSessionID {
		b.pendingSummary = ""
	}
}

// Port of pi-claude-bridge src/session-store.ts: the persisted pointer from a pi session to the Claude Code session its
// turns run on, so a restart or /reload forks that session at its last valid cut instead of importing pi's history.

const stateFormatVersion = 1

// SessionState mirrors the Claude Code conversation one pi session's turns run on.
type SessionState struct {
	Recording

	CCSessionID string
	Cwd         string
	Model       string
	// PromptDigest is the digest of the system prompt append CC recorded for this session, which it replays on every
	// resume until a full import.
	PromptDigest string
	// DirtyTail: the recording may not cover the tail of the file (an abort, a discard, a loaded pointer), so the next
	// sync compares content rather than reusing.
	DirtyTail bool
}

func sessionsDir(agentDir string) string { return filepath.Join(config.StateDir(agentDir), "sessions") }

// utf16UnitBytes is the size of one UTF-16 code unit.
const utf16UnitBytes = 2

// stateFileName hashes the pi session id as the TypeScript does (sha256 over UTF-16LE).
func stateFileName(piSessionID string) string {
	units := utf16.Encode([]rune(piSessionID))

	buf := make([]byte, utf16UnitBytes*len(units))
	for i, u := range units {
		binary.LittleEndian.PutUint16(buf[utf16UnitBytes*i:], u)
	}

	sum := sha256.Sum256(buf)

	return "s-" + hex.EncodeToString(sum[:]) + ".json"
}

func statePath(agentDir, piSessionID string) string {
	return filepath.Join(sessionsDir(agentDir), stateFileName(piSessionID))
}

type storedState struct {
	Version      int       `json:"version"`
	CCSessionID  string    `json:"ccSessionId"`
	Cwd          string    `json:"cwd"`
	Model        string    `json:"model"`
	PromptDigest string    `json:"promptDigest"`
	Digests      []string  `json:"digests"`
	UUIDs        []*string `json:"uuids"`
	Cuttable     []bool    `json:"cuttable"`
}

// LoadSessionState reads the persisted state for piSessionID: nil with no error when there is none, nil with a reason
// when the file is rejected (invalid, another version), the state marked dirty otherwise.
func LoadSessionState(agentDir, piSessionID string) (state *SessionState, rejected string, err error) {
	data, err := os.ReadFile(statePath(agentDir, piSessionID))
	if errors.Is(err, os.ErrNotExist) {
		return nil, "", nil
	}

	if err != nil {
		return nil, "", fmt.Errorf("read session state: %w", err)
	}

	state, rejected = decodeSessionState(data)

	return state, rejected, nil
}

// decodeSessionState turns the stored bytes into a dirty state, or says why they are rejected.
func decodeSessionState(data []byte) (state *SessionState, rejected string) {
	var raw map[string]json.RawMessage

	err := json.Unmarshal(data, &raw)
	if err != nil {
		if _, ok := errors.AsType[*json.SyntaxError](err); ok {
			return nil, "invalid JSON"
		}

		return nil, "expected an object"
	}

	if raw == nil {
		return nil, "expected an object"
	}

	if reason := checkStoredFields(raw); reason != "" {
		return nil, reason
	}

	var stored storedState

	err = json.Unmarshal(data, &stored)
	if err != nil || stored.Digests == nil || stored.UUIDs == nil || stored.Cuttable == nil {
		return nil, "digests, uuids, and cuttable must be arrays"
	}

	rec, err := stored.recording()
	if err != nil {
		return nil, err.Error()
	}

	return &SessionState{
		CCSessionID: stored.CCSessionID, Cwd: stored.Cwd, Model: stored.Model, PromptDigest: stored.PromptDigest,
		Recording: rec, DirtyTail: true,
	}, ""
}

// recording builds the recording the file holds, or says why it breaks the slot invariants.
func (st storedState) recording() (Recording, error) {
	rec := Recording{Digests: st.Digests, UUIDs: make([]string, len(st.UUIDs)), Cuttable: st.Cuttable}
	for i, u := range st.UUIDs {
		if u == nil {
			continue
		}

		if *u == "" {
			return Recording{}, fmt.Errorf("%w: slot %d", ErrInvalidRecording, i)
		}

		rec.UUIDs[i] = *u
	}

	return rec, rec.Validate()
}

// checkStoredFields returns why the stored object lacks a required field, or "" when all are well formed.
func checkStoredFields(raw map[string]json.RawMessage) string {
	if _, ok := raw["version"]; !ok {
		return "missing version"
	}

	var version int
	if json.Unmarshal(raw["version"], &version) != nil || version != stateFormatVersion {
		return fmt.Sprintf("unsupported version; expected %d", stateFormatVersion)
	}

	for _, key := range []string{keyCCSessionID, keyCwd, keyModel, keyPromptDigest, "digests", "uuids", "cuttable"} {
		if _, ok := raw[key]; !ok {
			return "missing " + key
		}
	}

	for _, key := range []string{keyCCSessionID, keyCwd, keyModel, keyPromptDigest} {
		var s string
		if json.Unmarshal(raw[key], &s) != nil {
			return key + " must be a string"
		}

		if s == "" {
			return key + " must not be empty"
		}
	}

	return ""
}

// SaveSessionState writes state atomically (a fresh temp file renamed over the target), readable by the user only.
func SaveSessionState(agentDir, piSessionID string, state SessionState) error {
	for key, v := range map[string]string{
		keyCCSessionID: state.CCSessionID, keyCwd: state.Cwd, keyModel: state.Model, keyPromptDigest: state.PromptDigest,
	} {
		if v == "" {
			return fmt.Errorf("save session state: %s: %w", key, errEmptyKey)
		}
	}

	err := state.Validate()
	if err != nil {
		return err
	}

	stored := storedState{
		Version: stateFormatVersion, CCSessionID: state.CCSessionID, Cwd: state.Cwd, Model: state.Model,
		PromptDigest: state.PromptDigest, Digests: state.Digests, UUIDs: make([]*string, len(state.UUIDs)),
		Cuttable: state.Cuttable,
	}
	for i := range state.UUIDs {
		if state.UUIDs[i] != "" {
			u := state.UUIDs[i]
			stored.UUIDs[i] = &u
		}
	}

	contents, err := json.Marshal(stored)
	if err != nil {
		return fmt.Errorf("encode session state: %w", err)
	}

	return writeFileAtomic(sessionsDir(agentDir), statePath(agentDir, piSessionID), contents)
}

// writeFileAtomic writes contents to a fresh temp file in dir, readable by the user only, and renames it to target.
func writeFileAtomic(dir, target string, contents []byte) error {
	err := os.MkdirAll(dir, stateDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	//nolint:gosec // G302: the CLI's own file mode stays, so Claude Code can read it
	err = os.Chmod(dir, stateDirMode)
	if err != nil {
		return fmt.Errorf("restrict %s: %w", dir, err)
	}

	tmp := filepath.Join(dir, "."+newUUID()+".tmp")

	f, err := os.OpenFile(filepath.Clean(tmp), os.O_WRONLY|os.O_CREATE|os.O_EXCL, stateFileMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", tmp, err)
	}

	_, err = f.Write(contents)
	if err != nil {
		_ = f.Close()      // nothing to do if close fails during teardown
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = f.Close()
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return fmt.Errorf("close %s: %w", tmp, err)
	}

	err = os.Chmod(tmp, stateFileMode)
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return fmt.Errorf("restrict %s: %w", tmp, err)
	}

	err = os.Rename(tmp, target)
	if err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}

	return nil
}

// Modes of the persisted session pointers: the user alone reads them.
const (
	stateDirMode  os.FileMode = 0o700
	stateFileMode os.FileMode = 0o600
)

// DeleteSessionState removes the persisted state; a missing file is fine.
func DeleteSessionState(agentDir, piSessionID string) error {
	err := os.Remove(statePath(agentDir, piSessionID))
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("delete session state: %w", err)
	}

	return nil
}

// Per-session state (index.ts "Session persistence").

// sessionStateFor returns the mirror for piSessionID, or nil when it has none.
func (b *Bridge) sessionStateFor(piSessionID string) *SessionState {
	if piSessionID == "" {
		return nil
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	if !b.loaded[piSessionID] {
		b.known[piSessionID] = true
		b.loaded[piSessionID] = true

		stored, rejected, err := LoadSessionState(b.deps.AgentDir, piSessionID)
		if err != nil {
			b.debugf("session state: %s: %v", piSessionID, err)
		}

		if rejected != "" {
			b.diagDump(
				"session_state_rejected",
				map[string]any{"piSessionId": piSessionID, keyMessage: "Rejected persisted Claude session state: " + rejected},
			)
		}

		if stored != nil {
			b.sessions[piSessionID] = stored
		}
	}

	return b.sessions[piSessionID]
}

// setSessionStateFor replaces (or plants) the mirror; nil removes it.
func (b *Bridge) setSessionStateFor(piSessionID string, state *SessionState) {
	if piSessionID == "" {
		return
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	b.known[piSessionID] = true

	b.loaded[piSessionID] = true
	if state == nil {
		delete(b.sessions, piSessionID)
	} else {
		b.sessions[piSessionID] = state
	}
}

// inheritSessionState plants the parent's mirror, dirty, for a pi fork or clone, so its first turn forks the parent's
// Claude Code session instead of importing pi's history.
func (b *Bridge) inheritSessionState(parentFile, piSessionID string) error {
	f, err := os.Open(filepath.Clean(parentFile))
	if err != nil {
		// pi writes a session file at its first message, so a parent without one has no state.
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}

		return err
	}
	defer func() { _ = f.Close() }()

	r := bufio.NewReader(f)

	line, err := r.ReadBytes('\n')
	if err != nil && len(line) == 0 {
		return fmt.Errorf("read %s: %w", parentFile, errNoSessionHeader)
	}

	var header struct {
		Type string `json:"type"`
		ID   string `json:"id"`
	}
	if json.Unmarshal(line, &header) != nil || header.Type != "session" || header.ID == "" {
		return fmt.Errorf("read %s: %w", parentFile, errNoSessionHeader)
	}

	parent := b.sessionStateFor(header.ID)
	if parent == nil {
		return nil
	}

	inherited := *parent
	inherited.Recording = parent.Copy()
	inherited.DirtyTail = true
	b.setSessionStateFor(piSessionID, &inherited)
	b.debugf(
		"session_start:fork: inherited %s from piSession=%s into piSession=%s",
		short(parent.CCSessionID),
		header.ID,
		piSessionID,
	)

	return nil
}

// markRebuildForSession records that pi rewrote piSessionID's history (compact, tree): its mirror's tail is dirty and
// parked queries built from it go stale. Other sessions' mirrors are untouched; an unattributed rewrite marks nothing.
func (b *Bridge) markRebuildForSession(piSessionID, event string) {
	state := b.sessionStateFor(piSessionID)
	b.mu.Lock()
	if state != nil {
		state.DirtyTail = true
	}

	if piSessionID != "" {
		b.historyRewritten[piSessionID] = struct{}{}
	}

	b.armStaleContextsLocked()
	b.mu.Unlock()

	if state == nil {
		b.debugf("%s: history rewritten, no session to mark yet piSession=%s", event, orNone(piSessionID))

		return
	}

	b.debugf("%s: marking dirtyTail on session %s piSession=%s", event, short(state.CCSessionID), piSessionID)
}

func (b *Bridge) armStaleContextsLocked() {
	for c := range b.contexts {
		if _, ok := b.historyRewritten[c.piSessionID]; ok && c.piSessionID != "" {
			c.historyStale = true
		}
	}
}

// shortIDLength is how many leading characters of a session id the logs show.
const shortIDLength = 8

func short(id string) string {
	if len(id) > shortIDLength {
		return id[:shortIDLength]
	}

	return id
}

// lockSync serialises syncs on one pi session and returns the unlock func: the file I/O of two syncs for one session
// must not interleave.
func (b *Bridge) lockSync(piSessionID string) (unlock func()) {
	b.mu.Lock()

	m, ok := b.syncLocks[piSessionID]
	if !ok {
		m = &sync.Mutex{}
		b.syncLocks[piSessionID] = m
	}
	b.mu.Unlock()
	m.Lock()

	return m.Unlock
}

// Children that are stopping or finishing, registered before their state is committed: readers of their file wait for
// the real child exit, never just the end of its frames.

func (b *Bridge) setWriter(ccSessionID string, exited <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.writers[ccSessionID] = exited
}

// releaseWriter forgets the writer only while it is still exited's: a later query may already have claimed the slot.
func (b *Bridge) releaseWriter(ccSessionID string, exited <-chan struct{}) {
	b.mu.Lock()
	defer b.mu.Unlock()

	if b.writers[ccSessionID] == exited {
		delete(b.writers, ccSessionID)
	}
}

// waitForSessionWriter blocks until the child last writing ccSessionID has exited, or ctx ends. "" waits for nothing.
func (b *Bridge) waitForSessionWriter(ctx contextDone, ccSessionID string) error {
	if ccSessionID == "" {
		return nil
	}

	b.mu.Lock()
	exited := b.writers[ccSessionID]
	b.mu.Unlock()

	if exited == nil {
		return nil
	}

	select {
	case <-exited:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// contextDone is the part of context.Context waitForSessionWriter needs.
type contextDone interface {
	Done() <-chan struct{}
	Err() error
}

// Every function here that takes a *QueryContext locks q.mu itself, once, and calls only *Locked helpers underneath.

// markStreamComplete records that stream got its terminal event. The caller holds q.mu.
func (q *QueryContext) markStreamComplete(stream *sdk.ModelEventStream) {
	if stream == nil {
		return
	}

	if q.completedStreams == nil {
		q.completedStreams = map[*sdk.ModelEventStream]struct{}{}
	}

	q.completedStreams[stream] = struct{}{}
}

// recoverFrame keeps a panic from malformed input out of a long-lived process.
func (b *Bridge) recoverFrame(what string) {
	//nolint:revive // the shape follows the reference
	if r := recover(); r != nil {
		b.debugf("%s: recovered from panic: %v\n%s", what, r, debug.Stack())
	}
}

// claimCurrentPiStream makes stream the one events go to, warning when it replaces a stream that never got its terminal
// event.
func (b *Bridge) claimCurrentPiStream(stream *sdk.ModelEventStream, label string, q *QueryContext) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.currentPiStream != nil {
		if _, done := q.completedStreams[q.currentPiStream]; !done {
			b.debugf(
				"WARNING: currentPiStream overwritten before terminal event (%s); activeQuery=%t pendingHandlers=%d",
				label,
				q.activeQuery != nil,
				len(q.pendingToolCalls),
			)
		}
	}

	q.currentPiStream = stream
}

// pushLocked pushes an event carrying a deep copy of the turn so far.
func (q *QueryContext) pushLocked(event map[string]any) {
	event["partial"] = deepCopy(q.turnOutput)
	q.currentPiStream.Push(event)
}

func (q *QueryContext) ensureTurnStartedLocked() {
	if !q.turnStarted && q.currentPiStream != nil && q.turnOutput != nil {
		q.pushLocked(map[string]any{keyType: "start"})
		q.turnStarted = true
	}
}

// endStreamLocked pushes the terminal event and detaches the stream.
func (q *QueryContext) endStreamLocked(event map[string]any) {
	stream := q.currentPiStream
	stream.Push(event)
	q.markStreamComplete(stream)
	q.currentPiStream = nil
}

// finalizeCurrentStream ends the turn's stream: an error event when the turn failed, otherwise done, recording the
// emitted assistant first. The events carry copies, so a later change to turnOutput cannot rewrite what pi already
// received.
func (b *Bridge) finalizeCurrentStream(q *QueryContext, stopReason string) {
	q.mu.Lock()
	defer q.mu.Unlock()

	if q.currentPiStream == nil || q.turnOutput == nil {
		return
	}

	shown, err := json.Marshal(struct {
		StopReason any `json:"stopReason,omitempty"`
		Error      any `json:"error,omitempty"`
	}{q.turnOutput["stopReason"], q.turnOutput["errorMessage"]})
	if err != nil {
		shown = []byte(err.Error())
	}

	b.debugf("provider: finalizeCurrentStream called, stopReason=%s, turnOutput=%s", stopReason, shown)
	q.ensureTurnStartedLocked()

	if q.turnOutput["stopReason"] == kindError {
		q.endStreamLocked(map[string]any{keyType: kindError, keyReason: kindError, kindError: deepCopy(q.turnOutput)})

		return
	}

	reason := stopStop
	if stopReason == stopLength {
		reason = stopLength
	}

	b.recordAssistantEmissionLocked(q)
	q.endStreamLocked(map[string]any{keyType: eventDone, keyReason: reason, keyMessage: deepCopy(q.turnOutput)})
}

// endOnToolUseLocked ends the pi stream on a completed tool call; the MCP handler blocks Claude Code until pi delivers
// the result on its next call.
func (b *Bridge) endOnToolUseLocked(q *QueryContext) {
	q.turnOutput["stopReason"] = kindToolUseCamel
	b.expectWebCallsLocked(q)
	b.recordAssistantEmissionLocked(q)
	q.endStreamLocked(map[string]any{keyType: eventDone, keyReason: kindToolUseCamel, keyMessage: deepCopy(q.turnOutput)})
}

func (q *QueryContext) blocksLocked() []any {
	return list(q.turnOutput[keyContent])
}

// addBlockLocked appends block and returns its content index.
func (q *QueryContext) addBlockLocked(block map[string]any) int {
	blocks := append(q.blocksLocked(), block)
	q.turnOutput[keyContent] = blocks

	return len(blocks) - 1
}

func (q *QueryContext) toolCallIDsLocked() []string {
	ids := []string{}

	for _, b := range q.blocksLocked() {
		if m := obj(b); m[keyType] == kindToolCall {
			ids = append(ids, str(m["id"]))
		}
	}

	return ids
}

func (q *QueryContext) sawToolCallLocked() bool {
	return len(q.toolCallIDsLocked()) > 0
}

// emitLocked pushes a content event.
func (q *QueryContext) emitLocked(typ string, index int, extra map[string]any) {
	if q.currentPiStream == nil {
		return
	}

	event := map[string]any{keyType: typ, "contentIndex": index}
	maps.Copy(event, extra)

	q.pushLocked(event)
}

// processStreamEvent maps one stream_event frame to pi events.
func (b *Bridge) processStreamEvent(q *QueryContext, frame map[string]any) {
	defer b.recoverFrame("processStreamEvent")

	q.mu.Lock()
	defer q.mu.Unlock()

	if q.currentPiStream == nil || q.turnOutput == nil {
		return
	}

	q.turnSawStreamEvent = true
	event := obj(frame["event"])
	typ := str(event[keyType])

	switch typ {
	case "message_start":
		b.streamMessageStartLocked(q, obj(event[keyMessage]))
	case "content_block_start":
		b.streamBlockStartLocked(q, event)
	case "content_block_delta":
		b.streamBlockDeltaLocked(q, event)
	case "content_block_stop":
		b.streamBlockStopLocked(q, event)
	case "message_delta":
		b.streamMessageDeltaLocked(q, event)
	case "message_stop":
		b.streamMessageStopLocked(q)
	case "ping":
		// Keep-alive: nothing to map.
	default:
		b.debugf("processStreamEvent: unhandled event type %v", event[keyType])
	}
}

// streamMessageDeltaLocked records the stop reason and usage of a message. The caller holds q.mu.
func (b *Bridge) streamMessageDeltaLocked(q *QueryContext, event map[string]any) {
	q.turnOutput["stopReason"] = mapStopReason(str(obj(event[keyDelta])["stop_reason"]))
	if u := obj(event["usage"]); u != nil {
		b.recordUsage(q.turnOutput, parseSdkUsage(u), q.model)
	}
}

// streamMessageStopLocked closes a message, ending the pi stream when it held a completed tool call.
func (b *Bridge) streamMessageStopLocked(q *QueryContext) {
	b.dropUnfinishedStreamBlocksLocked(q, "message_stop for "+q.turnStreamMessageID)

	q.turnStreamOpen = false
	if q.turnSawToolCall {
		// The SDK still yields an assistant message for this turn; the caller skips it because the stream is gone.
		b.endOnToolUseLocked(q)
	}
}

// streamMessageStartLocked opens a new API message. The caller holds q.mu.
func (b *Bridge) streamMessageStartLocked(q *QueryContext, msg map[string]any) {
	// Still open from an earlier message_start: Claude Code gave up on that stream and is retrying it.
	if q.turnStreamOpen {
		b.dropAbandonedStreamBlocksLocked(q, fmt.Sprintf("restreamed as %v", msg["id"]))
	}

	q.turnToolCallIDs = []string{}

	q.turnStreamMessageID = str(msg["id"])
	if id := q.turnStreamMessageID; id != "" && !slices.Contains(q.turnAssistantIDs, id) {
		q.turnAssistantIDs = append(q.turnAssistantIDs, id)
	}

	q.turnStreamOpen = true

	q.turnStreamBlockStart = len(q.blocksLocked())
	if u := obj(msg["usage"]); u != nil {
		b.recordUsage(q.turnOutput, parseSdkUsage(u), q.model)
	}
}

// streamBlockStartLocked opens a content block in the pi message. The caller holds q.mu.
func (b *Bridge) streamBlockStartLocked(q *QueryContext, event map[string]any) {
	q.ensureTurnStartedLocked()

	cb := obj(event["content_block"])
	switch str(cb[keyType]) {
	case kindText:
		block := withIndex(map[string]any{keyType: kindText, kindText: ""}, event)
		q.emitLocked("text_start", q.addBlockLocked(block), nil)
	case kindThinking:
		block := withIndex(map[string]any{keyType: kindThinking, kindThinking: "", keyThinkingSignature: ""}, event)
		q.emitLocked("thinking_start", q.addBlockLocked(block), nil)
	case kindToolUse:
		piName, ok := q.piToolNameLocked(q.turnStreamMessageID, cb)
		if !ok {
			b.debugf(
				"processStreamEvent: skipping tool_use for %s [%s], not shown to pi: CC rejects it and retries, or runs it "+
					"itself (a web call after a pi tool call)",
				str(cb[keyName]),
				str(cb["id"]),
			)

			return
		}

		q.turnToolCallIDs = append(q.turnToolCallIDs, str(cb["id"]))

		input := obj(cb[keyInput])
		if input == nil {
			input = map[string]any{}
		}

		q.emitLocked("toolcall_start", q.addBlockLocked(withIndex(map[string]any{
			keyType: kindToolCall, "id": cb["id"], keyName: piName, keyArguments: input, "partialJson": "",
		}, event)), nil)
	default:
		b.debugf("processStreamEvent: unhandled content_block_start type %v", cb[keyType])
	}
}

// streamBlockDeltaLocked appends a delta to the block it names. The caller holds q.mu.
func (b *Bridge) streamBlockDeltaLocked(q *QueryContext, event map[string]any) {
	index, block := q.findBlockLocked(event["index"])
	if block == nil {
		return
	}

	delta := obj(event[keyDelta])
	switch dt := str(delta[keyType]); {
	case dt == "text_delta" && block[keyType] == kindText:
		block[kindText] = str(block[kindText]) + str(delta[kindText])
		q.emitLocked("text_delta", index, map[string]any{keyDelta: str(delta[kindText])})
	case dt == "thinking_delta" && block[keyType] == kindThinking:
		block[kindThinking] = str(block[kindThinking]) + str(delta[kindThinking])
		q.emitLocked("thinking_delta", index, map[string]any{keyDelta: str(delta[kindThinking])})
	case dt == "input_json_delta" && block[keyType] == kindToolCall:
		block["partialJson"] = str(block["partialJson"]) + str(delta["partial_json"])
		if args := parsePartialJSON(str(block["partialJson"])); args != nil {
			block[keyArguments] = args
		}

		q.emitLocked("toolcall_delta", index, map[string]any{keyDelta: str(delta["partial_json"])})
	case dt == "signature_delta" && block[keyType] == kindThinking:
		block[keyThinkingSignature] = str(block[keyThinkingSignature]) + str(delta["signature"])
	default:
		b.debugf("processStreamEvent: unhandled content_block_delta type %v", delta[keyType])
	}
}

// streamBlockStopLocked closes the block it names. The caller holds q.mu.
func (b *Bridge) streamBlockStopLocked(q *QueryContext, event map[string]any) {
	index, block := q.findBlockLocked(event["index"])
	if block == nil {
		return
	}

	delete(block, "index")

	switch block[keyType] {
	case kindText:
		q.emitLocked("text_end", index, map[string]any{keyContent: block[kindText]})
	case kindThinking:
		q.emitLocked("thinking_end", index, map[string]any{keyContent: block[kindThinking]})
	case kindToolCall:
		q.turnSawToolCall = true
		b.settleToolCallArgsLocked(q, block)
		delete(block, "partialJson")
		q.emitLocked("toolcall_end", index, map[string]any{kindToolCall: deepCopy(block)})
	default:
		// Other block kinds are never opened, so there is nothing to close.
	}
}

// settleToolCallArgsLocked sets a closed tool call's arguments.
func (b *Bridge) settleToolCallArgsLocked(q *QueryContext, block map[string]any) {
	if finished := q.finishedToolArgsLocked(str(block["id"])); finished != nil {
		block[keyArguments] = finished

		return
	}

	b.debugf(
		"WARNING: Claude Code's finished tool_use %s did not arrive before content_block_stop; keeping the streamed "+
			"arguments",
		str(block["id"]),
	)

	args := parsePartialJSON(str(block["partialJson"]))
	if args == nil {
		args = obj(block[keyArguments])
	}

	block[keyArguments] = mapToolArgs(str(block[keyName]), args)
}

// withIndex records Claude Code's block index; its absence from the block later marks a block that closed.
func withIndex(block, event map[string]any) map[string]any {
	if idx := event["index"]; idx != nil {
		block["index"] = idx
	}

	return block
}

// findBlockLocked finds the block carrying Claude Code's index (nil matches nil, as undefined === undefined does).
func (q *QueryContext) findBlockLocked(index any) (int, map[string]any) {
	for i, raw := range q.blocksLocked() {
		if m := obj(raw); m != nil && m["index"] == index {
			return i, m
		}
	}

	return -1, nil
}

// dropUnfinishedStreamBlocksLocked removes the blocks of the message that just stopped which never got their
// content_block_stop, because the stream was cut inside them: a tool call carrying whatever JSON survived, under an id
// Claude Code drops and never dispatches, or a thinking block with no signature.
func (b *Bridge) dropUnfinishedStreamBlocksLocked(q *QueryContext, why string) {
	blocks := q.blocksLocked()

	var dropped []string

	kept := append([]any{}, blocks[:min(q.turnStreamBlockStart, len(blocks))]...)
	for i := len(kept); i < len(blocks); i++ {
		m := obj(blocks[i])
		// index is deleted at content_block_stop, so it marks a block that never closed.
		if _, open := m["index"]; !open {
			kept = append(kept, blocks[i])

			continue
		}

		name := str(m[keyType])
		if id := str(m["id"]); id != "" {
			name += "[" + id + "]"
		}

		dropped = append(dropped, name)
	}

	if len(dropped) == 0 {
		return
	}

	q.turnOutput[keyContent] = kept

	b.debugf("dropUnfinishedStreamBlocks: %s; dropped %s", why, strings.Join(dropped, ","))

	q.turnToolCallIDs = q.toolCallIDsLocked()
	q.turnSawToolCall = q.sawToolCallLocked()
}

// dropAbandonedStreamBlocksLocked removes the blocks a stream Claude Code abandoned mid-message: a thinking block with
// no signature and a tool call CC will never dispatch would otherwise hang the turn or replay a broken block.
func (b *Bridge) dropAbandonedStreamBlocksLocked(q *QueryContext, why string) {
	blocks := q.blocksLocked()
	start := min(q.turnStreamBlockStart, len(blocks))

	types := make([]string, 0, len(blocks)-start)
	for _, raw := range blocks[start:] {
		types = append(types, str(obj(raw)[keyType]))
	}

	b.debugf(
		"dropAbandonedStreamBlocks: %s; dropped %d blocks from %s types=%s",
		why,
		len(types),
		q.turnStreamMessageID,
		strings.Join(types, ","),
	)

	q.turnOutput[keyContent] = append([]any{}, blocks[:start]...)
	q.turnAssistantIDs = slices.DeleteFunc(q.turnAssistantIDs, func(id string) bool { return id == q.turnStreamMessageID })
	q.turnToolCallIDs = []string{}
	q.turnSawToolCall = q.sawToolCallLocked()
	q.turnStreamOpen = false
}

// processAssistantMessage maps a complete assistant frame.
func (b *Bridge) processAssistantMessage(q *QueryContext, frame map[string]any) { //nolint:cyclop
	defer b.recoverFrame("processAssistantMessage")

	q.mu.Lock()
	defer q.mu.Unlock()

	msg := obj(frame[keyMessage])

	content, ok := msg[keyContent].([]any)
	if !ok || q.turnOutput == nil {
		return
	}
	// Claude Code reports API failures and its own notices as a <synthetic> assistant message: a report, not model
	// output.
	if msg[keyModel] == modelSynthetic {
		b.keepSyntheticLocked(q, msg, content)

		return
	}

	id := str(msg["id"])
	if !b.acceptFallbackLocked(q, id) {
		return
	}
	// Later blocks of the same id continue the message rather than starting it over (the SDK hands a fallback over one
	// block per message).
	if id != q.turnStreamMessageID {
		q.turnStreamMessageID = id
		if id != "" && !slices.Contains(q.turnAssistantIDs, id) {
			q.turnAssistantIDs = append(q.turnAssistantIDs, id)
		}

		q.turnToolCallIDs = []string{}
	}

	types := make([]string, 0, len(content))
	for _, raw := range content {
		types = append(types, str(obj(raw)[keyType]))
	}

	b.debugf("processAssistantMessage fallback: %d blocks, types=%s", len(content), strings.Join(types, ","))

	for _, raw := range content {
		b.emitFallbackBlockLocked(q, id, obj(raw))
	}

	if u := obj(msg["usage"]); u != nil {
		b.recordUsage(q.turnOutput, parseSdkUsage(u), q.model)
	}

	if q.turnSawToolCall && q.currentPiStream != nil {
		b.endOnToolUseLocked(q)
	}
}

// acceptFallbackLocked reports whether the assistant message id is new content, and notes it as the turn's
// non-streaming fallback. The caller holds q.mu.
func (b *Bridge) acceptFallbackLocked(q *QueryContext, id string) bool {
	if !q.turnSawStreamEvent || (id != "" && id == q.turnFallbackMessageID) {
		return true
	}

	// Same id was already delivered; a new id is CC's non-streaming fallback.
	if id == "" || q.turnStreamMessageID == "" || id == q.turnStreamMessageID {
		return false
	}

	if q.turnStreamOpen {
		b.dropAbandonedStreamBlocksLocked(q, "non-streaming fallback "+id)
	}

	q.turnFallbackMessageID = id

	return true
}

// keepSyntheticLocked keeps the text of a <synthetic> report on the turn without emitting events.
func (b *Bridge) keepSyntheticLocked(q *QueryContext, msg map[string]any, content []any) {
	if q.turnSawStreamEvent && q.turnStreamOpen {
		b.dropAbandonedStreamBlocksLocked(q, "synthetic failure report")
	}

	b.debugf("processAssistantMessage: <synthetic> message, keeping %d block(s) off the stream", len(content))

	for _, raw := range content {
		block := obj(raw)
		if block[keyType] == kindText && str(block[kindText]) != "" {
			q.addBlockLocked(map[string]any{keyType: kindText, kindText: block[kindText]})
		} else {
			b.debugf("processAssistantMessage: unhandled <synthetic> block type %v", block[keyType])
		}
	}

	if u := obj(msg["usage"]); u != nil {
		b.recordUsage(q.turnOutput, parseSdkUsage(u), q.model)
	}
}

// emitFallbackBlockLocked delivers one block of a non-streaming message as the events a stream would have produced.
func (b *Bridge) emitFallbackBlockLocked(q *QueryContext, id string, block map[string]any) {
	switch block[keyType] {
	case kindText:
		text := str(block[kindText])
		if text == "" {
			return
		}

		q.ensureTurnStartedLocked()
		idx := q.addBlockLocked(map[string]any{keyType: kindText, kindText: text})
		q.emitLocked("text_start", idx, nil)
		q.emitLocked("text_delta", idx, map[string]any{keyDelta: text})
		q.emitLocked("text_end", idx, map[string]any{keyContent: text})
	case kindThinking:
		thinking := str(block[kindThinking])

		q.ensureTurnStartedLocked()
		idx := q.addBlockLocked(
			map[string]any{keyType: kindThinking, kindThinking: thinking, keyThinkingSignature: str(block["signature"])},
		)
		q.emitLocked("thinking_start", idx, nil)

		if thinking != "" {
			q.emitLocked("thinking_delta", idx, map[string]any{keyDelta: thinking})
		}

		q.emitLocked("thinking_end", idx, map[string]any{keyContent: thinking})
	case kindToolUse:
		b.emitFallbackToolCallLocked(q, id, block)
	default:
		b.debugf("processAssistantMessage: unhandled block type %v", block[keyType])
	}
}

// emitFallbackToolCallLocked delivers a tool_use block of a non-streaming message. The caller holds q.mu.
func (b *Bridge) emitFallbackToolCallLocked(q *QueryContext, id string, block map[string]any) {
	piName, ok := q.piToolNameLocked(id, block)
	if !ok {
		b.debugf(
			"processAssistantMessage: skipping tool_use for %s [%s], not shown to pi: CC rejects it and retries, or runs "+
				"it itself (a web call after a pi tool call)",
			str(block[keyName]),
			str(block["id"]),
		)

		return
	}

	q.ensureTurnStartedLocked()
	q.turnSawToolCall = true
	q.turnToolCallIDs = append(q.turnToolCallIDs, str(block["id"]))
	idx := q.addBlockLocked(map[string]any{
		keyType: kindToolCall, "id": block["id"], keyName: piName, keyArguments: mapToolArgs(piName, obj(block[keyInput])),
	})
	q.emitLocked("toolcall_start", idx, nil)
	q.emitLocked("toolcall_end", idx, map[string]any{kindToolCall: deepCopy(q.blocksLocked()[idx])})
}

// recordUsage applies one usage frame and logs the same debug line at every call site.
func (b *Bridge) recordUsage(output map[string]any, usage SdkUsage, model map[string]any) {
	report := updateUsage(output, usage, model)
	u := obj(output["usage"])

	reasoning := ""
	if report.Reasoning != nil {
		reasoning = fmt.Sprintf(" reasoning=%d", *report.Reasoning)
	}

	b.debugf(
		"usage: in=%v out=%v cacheRead=%v cacheWrite=%v total=%v%s cachePct=%d%% model=%v",
		u[keyInput], u[keyOutput], u[keyCacheRead], u[keyCacheWrite], u["totalTokens"], reasoning, report.CachePct,
		model["id"],
	)

	if trace.Enabled() {
		trace.Event("usage", map[string]any{
			keyModel: model["id"], keyInput: u[keyInput], keyOutput: u[keyOutput],
			keyCacheRead: u[keyCacheRead], keyCacheWrite: u[keyCacheWrite], "cacheWrite1h": u["cacheWrite1h"],
		})
	}
}

// logServedContextWindow logs the context window an SDK result message says was served, which can differ from the one
// pi registered (issue #18).
func (b *Bridge) logServedContextWindow(label string, frame, model map[string]any) {
	usage := obj(frame["modelUsage"])

	keys := make([]string, 0, len(usage))
	for k := range usage {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	show := func(v any) any {
		if v == nil {
			return "?"
		}

		return v
	}
	for _, k := range keys {
		v := obj(usage[k])
		b.debugf("%s: served contextWindow=%v maxOutputTokens=%v servedModel=%s registered=%v",
			label, show(v["contextWindow"]), show(v["maxOutputTokens"]), k, model["contextWindow"])
	}
}

func mapStopReason(s string) string {
	switch s {
	case kindToolUse:
		return kindToolUseCamel
	case "max_tokens":
		return stopLength
	}

	return stopStop
}

// parsePartialJSON returns the decoded object, or nil when s is empty or not a JSON object.
func parsePartialJSON(s string) map[string]any {
	if s == "" {
		return nil
	}

	var m map[string]any

	err := json.Unmarshal([]byte(s), &m)
	if err != nil {
		return nil
	}

	return m
}

// deepCopy copies the JSON-shaped values assistant messages are made of.
func deepCopy(v any) any {
	switch t := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(t))
		for k, e := range t {
			out[k] = deepCopy(e)
		}

		return out
	case []any:
		out := make([]any, len(t))
		for i, e := range t {
			out[i] = deepCopy(e)
		}

		return out
	}

	return v
}

// typed returns v as a T, or T's zero value when v holds something else.
func typed[T any](v any) T {
	t, ok := v.(T)
	if !ok {
		var zero T

		return zero
	}

	return t
}

func obj(v any) map[string]any { return typed[map[string]any](v) }

func str(v any) string { return typed[string](v) }

func list(v any) []any { return typed[[]any](v) }

// SyncResult is the outcome of syncSharedSession (index.ts SyncResult).
type SyncResult struct {
	// SessionID is the Claude Code session to resume, "" for a fresh launch.
	SessionID string
	// TargetSessionID is the session the query writes: SessionID when reused, else the one this sync minted (a fork's
	// target, a prewritten import, a clean start).
	TargetSessionID string
	Created         bool
	// ForkAt is the uuid to fork SessionID at into TargetSessionID; "" otherwise.
	ForkAt   string
	Recorded Recording
	// State is the identity token of the mirror this sync read, retained until progress or completion commits this
	// query; nil when the session had none.
	State *SessionState
	// Path is the decision, for the debug log and tests: reuse, fork, prefix-write, rebuild or clean-start.
	Path string
}

// turnStart is the index of the first message of the current user turn: the trailing run of user messages not yet
// written into the Claude Code session.
func turnStart(messages []map[string]any) int {
	i := len(messages)
	for i > 0 && messages[i-1]["role"] == kindUser {
		i--
	}

	return i
}

func rawRecords(records []ccsession.Record) []ccsession.RawRecord {
	out := make([]ccsession.RawRecord, len(records))
	for i, r := range records {
		out[i] = r.Raw
	}

	return out
}

// syncRow is the decision a sync took, numbered as the TypeScript's table of rows.
type syncRow int

const (
	rowUnattributed  syncRow = 0 // the call names no pi session: always a full import
	rowCleanStart    syncRow = 1 // no state and no prior messages
	rowNoState       syncRow = 2 // no state but prior messages to import
	rowModelOrPrompt syncRow = 3 // the model or the system prompt append changed
	rowReuse         syncRow = 4 // the recording equals pi's history
	rowRebuild       syncRow = 5 // nothing of the recording is kept
	rowFork          syncRow = 6 // the cut is the whole prior history
	rowPrefixWrite   syncRow = 7 // the cut is shorter than the prior history
)

// syncRun is one sync in flight: what its decisions and its two write paths share.
type syncRun struct {
	b         *Bridge
	state     *SessionState
	priors    []map[string]any
	custom    map[string]string
	claudeDir string
	compared  Comparison
	session   *ccsession.Session
	target    string
	decision  func(path, after string)
}

// syncOutcome is how a write path ended: the recording, the records written, the decision's name, and for a fork the
// finished result.
type syncOutcome struct {
	recorded Recording
	records  int
	path     string
	fork     *SyncResult
}

// syncSharedSession compares pi's values with the session's recording, then keeps Claude Code's own records up to the
// last valid cut: reuse when equal, fork when the cut is the whole prior history, a prefix write when it is shorter, a
// full import otherwise.
func (b *Bridge) syncSharedSession(
	host Host, piSessionID string, messages []map[string]any, custom map[string]string, cwd, modelID, promptDigest string,
) (SyncResult, error) {
	history := convert.NonSystemMessages(anySlice(messages))
	priors := history[:turnStart(history)]

	unlock := b.lockSync(piSessionID)
	defer unlock()

	claudeDir := b.accountDir(piSessionID) // pigpen: account profiles
	before := b.sessionStateFor(piSessionID)

	priorDigests, err := digest.Messages(priors)
	if err != nil {
		return SyncResult{}, fmt.Errorf("sync: %w", err)
	}

	compared := Comparison{}
	if before != nil {
		compared = CompareHistory(priorDigests, before.Recording)
	}

	state, missingFile, err := b.dropMissingTranscript(piSessionID, claudeDir, before)
	if err != nil {
		return SyncResult{}, err
	}

	row, reason := b.planSync(piSessionID, state, compared, len(priors), cwd, modelID, promptDigest, missingFile)

	decision := b.syncDecisionLogger(piSessionID, before, compared, len(priors), row, reason)

	if row == rowReuse {
		decision("reuse", state.CCSessionID)

		return reuseResult(state), nil
	}

	session, err := ccsession.Create(ccsession.Options{ProjectPath: cwd, Model: modelID, ClaudeDir: claudeDir})
	if err != nil {
		return SyncResult{}, fmt.Errorf("sync: create session: %w", err)
	}

	run := &syncRun{
		b: b, state: state, priors: priors, custom: custom, claudeDir: claudeDir, compared: compared,
		session: session, target: session.ID(), decision: decision,
	}

	var outcome syncOutcome
	if row == rowFork || row == rowPrefixWrite {
		outcome, err = run.keepPrefix(row)
	} else {
		outcome, err = run.rebuild()
	}

	if err != nil {
		return SyncResult{}, err
	}

	return run.finish(host, cwd, outcome), nil
}

// reuseResult is the sync result of a session whose recording already equals pi's history.
func reuseResult(state *SessionState) SyncResult {
	return SyncResult{
		SessionID: state.CCSessionID, TargetSessionID: state.CCSessionID, Recorded: state.Copy(), State: state,
		Path: "reuse",
	}
}

// finish verifies and logs the written session and builds the sync result. A fork's result is already complete.
func (r *syncRun) finish(host Host, cwd string, outcome syncOutcome) SyncResult {
	if outcome.fork != nil {
		return *outcome.fork
	}

	if outcome.records > 0 {
		r.b.verifyWrittenSession(host, r.session.Path(), r.target, outcome.records, cwd)
	}

	r.decision(outcome.path, r.target)
	r.b.debugSessionPaths(short(r.target), cwd, r.session.Path())

	resume := ""
	if outcome.records > 0 {
		resume = r.target
	}

	return SyncResult{
		SessionID: resume, TargetSessionID: r.target, Created: true, Recorded: outcome.recorded, State: r.state,
		Path: outcome.path,
	}
}

// planSync decides what a sync does for a session and names why.
func (b *Bridge) planSync(
	piSessionID string, state *SessionState, compared Comparison, priors int, cwd, modelID, promptDigest string,
	missingFile bool,
) (row syncRow, reason string) {
	promptChanged := state != nil && state.PromptDigest != promptDigest
	if promptChanged {
		b.debugf("sync: system prompt append changed; importing pi history piSession=%s", piSessionID)
	}

	cwdChanged := state != nil && safeRealpath(state.Cwd) != safeRealpath(cwd)
	row = classifySync(piSessionID, state, compared, priors, modelID, promptChanged, cwdChanged)
	reason = syncReason(piSessionID, state, compared, row, modelID, missingFile, promptChanged, cwdChanged)

	return row, reason
}

// anySlice widens the messages for the conversion helpers that take any.
func anySlice(messages []map[string]any) []any {
	all := make([]any, len(messages))
	for i, m := range messages {
		all[i] = m
	}

	return all
}

// syncDecisionLogger returns the function that logs and traces the path a sync took.
func (b *Bridge) syncDecisionLogger(
	piSessionID string, before *SessionState, compared Comparison, priors int, row syncRow, reason string,
) func(path, after string) {
	return func(path, after string) {
		from := valueNone
		if before != nil {
			from = before.CCSessionID
		}

		b.debugf("syncResult: path=%s sessionId=%s from=%s priors=%d commonPrefix=%d cutCount=%d row=%d reason=%s "+
			"piSession=%s", path, after, from, priors, compared.CommonPrefix, compared.CutCount, row, reason,
			orNone(piSessionID))
		trace.Event("decision", map[string]any{
			"piSession": piSessionID, keyPath: path, "ccSession": after, "from": from,
			"commonPrefix": compared.CommonPrefix, "cutCount": compared.CutCount, keyReason: reason,
		})
	}
}

// dropMissingTranscript forgets a mirror whose Claude Code transcript is gone, so the history is imported anew.
func (b *Bridge) dropMissingTranscript(
	piSessionID, claudeDir string, state *SessionState,
) (kept *SessionState, missing bool, err error) {
	if state == nil {
		return nil, false, nil
	}

	_, statErr := os.Stat(ccsession.SessionPath(claudeDir, state.Cwd, state.CCSessionID))
	if statErr == nil {
		return state, false, nil
	}

	if !errors.Is(statErr, os.ErrNotExist) {
		return nil, false, fmt.Errorf("sync: %w", statErr)
	}

	b.debugf("sync: missing transcript %s in recorded cwd=%s; importing pi history", state.CCSessionID, state.Cwd)
	b.setSessionStateFor(piSessionID, nil)

	deleteErr := DeleteSessionState(b.deps.AgentDir, piSessionID)
	if deleteErr != nil {
		b.debugf("sync: delete persisted state: %v", deleteErr)
	}

	return nil, true, nil
}

// classifySync picks the row of the decision table for one sync.
func classifySync(
	piSessionID string, state *SessionState, compared Comparison, priors int, modelID string,
	promptChanged, cwdChanged bool,
) syncRow {
	switch {
	case piSessionID == "":
		return rowUnattributed
	case state == nil && priors > 0:
		return rowNoState
	case state == nil:
		return rowCleanStart
	case state.Model != modelID || promptChanged:
		return rowModelOrPrompt
	case cwdChanged:
		return rowRebuild
	default:
		return classifyHistory(state, compared, priors)
	}
}

// classifyHistory picks the row for a session whose model, prompt and cwd are unchanged, from how its recording
// compares with pi's history.
func classifyHistory(state *SessionState, compared Comparison, priors int) syncRow {
	switch {
	case compared.Equal && !state.DirtyTail:
		return rowReuse
	case compared.CutCount == 0:
		return rowRebuild
	case compared.CutCount == priors:
		return rowFork
	default:
		return rowPrefixWrite
	}
}

// syncReason names why a sync took its row, for the debug log and the trace.
func syncReason(
	piSessionID string, state *SessionState, compared Comparison, row syncRow, modelID string, missingFile, promptChanged,
	cwdChanged bool,
) string {
	switch {
	case piSessionID == "":
		return "unattributed-history"
	case missingFile:
		return "missing-transcript"
	case state == nil:
		return "no-state"
	case state.Model != modelID:
		return "model-changed"
	case promptChanged:
		return "prompt-changed"
	case cwdChanged:
		return "cwd-changed"
	case row == rowReuse:
		return "equal-digests"
	case state.DirtyTail && compared.Equal:
		return "dirty-tail"
	default:
		return "history-difference"
	}
}

// keepPrefix writes the new session from the part of the old transcript up to the cut: a fork when the cut is the whole
// prior history, otherwise the prefix plus an import of the rest.
func (r *syncRun) keepPrefix(row syncRow) (syncOutcome, error) {
	state := r.state

	transcript, err := ccsession.ReadTranscript(state.CCSessionID, state.Cwd, r.claudeDir)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	cut, err := ResolveRecordingCut(transcript, state.Recording, r.compared.CutCount)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	recorded := state.Prefix(r.compared.CutCount)

	if row == rowFork {
		r.decision("fork", r.target)

		return syncOutcome{fork: &SyncResult{
			SessionID: state.CCSessionID, TargetSessionID: r.target, Created: true, ForkAt: cut.UUID,
			Recorded: recorded, State: state, Path: "fork",
		}}, nil
	}

	rest := r.priors[r.compared.CutCount:]
	replaced := transcript[cut.Index+1:]

	results, err := RecordedToolResults(replaced, state.Digests, rest)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	carried := convert.CollectCarriedAttachments(rawRecords(replaced))

	suffix, err := ImportHistory(r.session, rest, r.custom, carried, results)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	recorded = Recording{
		Digests: append(recorded.Digests, suffix.Digests...), UUIDs: append(recorded.UUIDs, suffix.UUIDs...),
		Cuttable: append(recorded.Cuttable, suffix.Cuttable...),
	}

	records, err := ccsession.SavePrefixSession(r.session, transcript[:cut.Index+1], cut.UUID)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	return syncOutcome{recorded: recorded, records: records, path: "prefix-write"}, nil
}

// rebuild imports the whole prior history into the new session; nothing of the old recording is kept.
func (r *syncRun) rebuild() (syncOutcome, error) {
	// Nothing is kept, but the old transcript's @file expansions and tool results still belong to messages pi kept
	// unchanged.
	var (
		transcript []ccsession.Record
		digests    []string
	)

	if r.state != nil {
		var err error

		transcript, err = ccsession.ReadTranscript(r.state.CCSessionID, r.state.Cwd, r.claudeDir)
		if err != nil {
			return syncOutcome{}, fmt.Errorf("sync: %w", err)
		}

		digests = r.state.Digests
	}

	results, err := RecordedToolResults(transcript, digests, r.priors)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	recorded, err := ImportHistory(
		r.session, r.priors, r.custom, convert.CollectCarriedAttachments(rawRecords(transcript)), results,
	)
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: %w", err)
	}

	err = r.session.Save()
	if err != nil {
		return syncOutcome{}, fmt.Errorf("sync: save session %s: %w", short(r.target), err)
	}

	outcome := syncOutcome{recorded: recorded, records: len(r.session.Records()), path: "rebuild"}
	if outcome.records == 0 {
		outcome.path = "clean-start"
	}

	return outcome, nil
}

// verifyWrittenSession sanity-checks the file just written.
func (b *Bridge) verifyWrittenSession(host Host, jsonlPath, sessionID string, recordCount int, cwd string) {
	for _, msg := range ccsession.VerifyWrittenSession(jsonlPath, sessionID, recordCount) {
		b.debugf("WARNING session verify: %s", msg)

		cfgDir := envOr("CLAUDE_CONFIG_DIR", "(unset)")

		hint := " (rerun with debug enabled to capture a debug log)"
		if b.deps.Debug {
			hint = " and attach the debug log"
		}

		if host != nil {
			host.Notify(fmt.Sprintf("Session file issue: %s\ncwd=%s realpath=%s CLAUDE_CONFIG_DIR=%s\n"+
				"Please copy and paste this message into a new issue at https://github.com/balcsida/pig-claude-bridge/issues/new%s",
				msg, cwd, safeRealpath(cwd), cfgDir, hint), "warning")
		}

		b.diagDump(
			"session_verify_fail",
			map[string]any{
				"msg": msg, "jsonlPath": jsonlPath, keyCwd: cwd, "realpath": safeRealpath(cwd), "claudeConfigDir": cfgDir,
			},
		)
	}
}

func envOr(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return v
	}

	return fallback
}

func safeRealpath(p string) string {
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		return "<failed: " + err.Error() + ">"
	}

	return r
}

// debugSessionPaths logs where a session file was just written, to catch pi and Claude Code disagreeing about the
// project directory (symlinks, CLAUDE_CONFIG_DIR).
func (b *Bridge) debugSessionPaths(label, cwd, jsonlPath string) {
	if !b.deps.Debug {
		return
	}

	realCwd := safeRealpath(cwd)
	size := ""

	exists := false

	st, err := os.Stat(jsonlPath)
	if err == nil {
		exists, size = true, fmt.Sprintf(" size=%d", st.Size())
	}

	b.debugf("%s: cwd=%s", label, cwd)

	if realCwd != cwd {
		b.debugf("%s: realpath(cwd)=%s (DIFFERS — symlink-resolved path is what CC uses)", label, realCwd)
	}

	b.debugf("%s: jsonlPath=%s", label, jsonlPath)
	b.debugf("%s: fileExists=%t%s", label, exists, size)
	b.debugf(
		"%s: env.CLAUDE_CONFIG_DIR=%s HOME=%s", label, envOr("CLAUDE_CONFIG_DIR", "(unset)"), envOr("HOME", "(unset)"),
	)
}

// deliverToolResults releases this turn's tool results to their MCP handlers, after first pushing any steer to Claude
// Code.
func (b *Bridge) deliverToolResults(
	ctx context.Context, host Host, q *QueryContext, results []convert.McpResult, steer []any, history []map[string]any,
) {
	contextLength := len(history)

	err := q.recording.Results(history)
	if err != nil {
		b.debugf("recording: tool results could not be digested: %v", err)
	}

	if len(steer) > 0 {
		b.pushSteer(ctx, q, steer, history)
	}

	q.mu.Lock()
	releases, logs := q.claimResultsLocked(results, contextLength)
	waiting := len(q.pendingToolCalls)
	q.mu.Unlock()

	for _, l := range logs {
		b.debugf("%s", l)
	}

	for _, r := range releases {
		r.pending.Resolve(r.result)
	}

	if waiting > 0 {
		b.debugf("WARNING: %d MCP handlers still waiting after delivering %d results", waiting, len(results))

		if host != nil {
			host.Notify(
				fmt.Sprintf("Claude bridge: %d tool handler(s) still waiting — provider may be stuck", waiting), "warning",
			)
		}
	}
}

// resultRelease is a tool result paired with the handler parked for it.
type resultRelease struct {
	pending PendingToolCall
	result  convert.McpResult
}

// claimResultsLocked pairs each result with its parked handler, or queues it for a handler that has not arrived.
func (q *QueryContext) claimResultsLocked(
	results []convert.McpResult, contextLength int,
) (releases []resultRelease, logs []string) {
	logs = append(logs, fmt.Sprintf(
		"provider: tool results, %d results, %d waiting handlers, ctx.msgs=%d",
		len(results), len(q.pendingToolCalls), contextLength,
	))

	for _, result := range results {
		id := result.ToolCallID
		pending, parked := q.pendingToolCalls[id]

		switch {
		case parked && id != "":
			delete(q.pendingToolCalls, id)

			releases = append(releases, resultRelease{pending, result})

			errored := ""
			if result.IsError {
				errored = " (error)"
			}

			logs = append(logs, fmt.Sprintf(
				"provider: resolving %s [%s]%s %s", pending.ToolName, id, errored,
				truncateRunes(jsonForLog(result.Content), toolResultLogRunes),
			))
		case id != "":
			q.pendingResults[id] = result
			logs = append(logs, fmt.Sprintf("provider: queued result [%s] (%d pending)", id, len(q.pendingResults)))
		default:
			logs = append(logs, "WARNING: tool result without toolCallId, cannot match")
		}

		if len(q.pendingToolCalls) > 0 && len(q.pendingResults) > 0 {
			logs = append(logs, fmt.Sprintf(
				"BUG: both maps non-empty! handlers=%d results=%d", len(q.pendingToolCalls), len(q.pendingResults),
			))
		}
	}

	return releases, logs
}

// pushSteer writes a steer to Claude Code's stdin and waits for the write.
func (b *Bridge) pushSteer(ctx context.Context, q *QueryContext, steer []any, history []map[string]any) {
	parts := make([]string, len(steer))
	for i, raw := range steer {
		if blk := obj(raw); blk[keyType] == kindText {
			parts[i] = str(blk[kindText])
		} else {
			parts[i] = "[image]"
		}
	}

	text := strings.Join(parts, "\n")

	q.mu.Lock()
	ps := q.promptStream

	uuid := ""
	if ps != nil {
		uuid = newUUID()
		// Registered before the write: a result can arrive during it.
		q.addPendingSteer(uuid)
	}
	q.mu.Unlock()

	if ps == nil {
		b.debugf("WARNING: steer with no prompt stream, dropping: %s", truncateRunes(text, steerLogRunes))

		return
	}

	err := q.recording.Users(history, turnStart(history), uuid, false, true)
	if err != nil {
		b.debugf("recording: steer could not be digested: %v", err)
	}

	msg := userMessage(steer, "next")

	msg.UUID = uuid

	err = ps.Push(ctx, msg)
	if err != nil {
		// The query is ending: further input would wedge tool-result delivery.
		q.mu.Lock()
		q.removePendingSteer(uuid)
		q.mu.Unlock()
		b.debugf("provider: steer push rejected, delivering tool result anyway: %v", err)

		return
	}

	b.debugf("provider: steer written to CC stdin before tool result: %s", truncateRunes(text, steerLogRunes))
}

// piToolNameFor maps a Claude Code tool name to pi's, trying the lower-cased name second.
func piToolNameFor(name string, customToolNameToPi map[string]string) (string, bool) {
	if pi, ok := customToolNameToPi[name]; ok {
		return pi, true
	}

	pi, ok := customToolNameToPi[strings.ToLower(name)]

	return pi, ok
}

// sdkKeyRenames returns the Claude Code parameter names that differ from pi's native ones, by lower-case tool name.
func sdkKeyRenames(toolName string) map[string]string {
	switch toolName {
	case "read", "write":
		return map[string]string{keyFilePath: keyPath}
	case "edit":
		return map[string]string{
			keyFilePath: keyPath, "old_string": "oldText", "new_string": "newText", "old_text": "oldText",
			"new_text": "newText",
		}
	default:
		return nil
	}
}

// mapToolArgs renames SDK tool args to pi's.
func mapToolArgs(toolName string, args map[string]any) map[string]any {
	renames := sdkKeyRenames(strings.ToLower(toolName))
	result := make(map[string]any, len(args))
	// Originals first, so a native key beats an alias that renames onto it.
	for key, value := range args {
		if _, aliased := renames[key]; !aliased {
			result[key] = value
		}
	}

	for _, key := range sortedKeys(args) {
		if piKey, aliased := renames[key]; aliased {
			if _, taken := result[piKey]; !taken {
				result[piKey] = args[key]
			}
		}
	}
	// Pi bash has no default timeout; add a safety default.
	if strings.ToLower(toolName) == "bash" && result["timeout"] == nil {
		result["timeout"] = 120
	}

	return result
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

// percentScale turns a 0..1 share into a percentage.
const percentScale = 100

// SdkUsage is the usage counters Claude Code reports (usage.ts SdkUsage).
type SdkUsage struct {
	InputTokens              *int
	OutputTokens             *int
	CacheReadInputTokens     *int
	CacheCreationInputTokens *int
	// CacheWrite1h is cache_creation.ephemeral_1h_input_tokens: the part of the cache write made with the 1-hour TTL.
	CacheWrite1h *int
	// ThinkingTokens is output_tokens_details.thinking_tokens; no flat spelling exists.
	ThinkingTokens *int
}

// UsageReport is what updateUsage derived but does not store on the message.
type UsageReport struct {
	// CachePct is the cache-read share of the prompt as a whole percentage; 0 when the prompt is empty.
	CachePct int
	// Reasoning is the thinking tokens carried by THIS frame, nil when it carried none.
	Reasoning *int
}

// parseSdkUsage reads a decoded usage object; anything that is not a number is absent.
func parseSdkUsage(raw map[string]any) SdkUsage {
	details := obj(raw["output_tokens_details"])
	creation := obj(raw["cache_creation"])

	return SdkUsage{
		InputTokens: optInt(raw["input_tokens"]), OutputTokens: optInt(raw["output_tokens"]),
		CacheReadInputTokens:     optInt(raw["cache_read_input_tokens"]),
		CacheCreationInputTokens: optInt(raw["cache_creation_input_tokens"]),
		CacheWrite1h:             optInt(creation["ephemeral_1h_input_tokens"]),
		ThinkingTokens:           optInt(details["thinking_tokens"]),
	}
}

func optInt(v any) *int {
	if f, ok := number(v); ok {
		n := int(f)

		return &n
	}

	return nil
}

// number reads any numeric representation a decoded frame or a Go-built map may hold.
func number(v any) (float64, bool) {
	switch n := v.(type) {
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	case float64:
		return n, true
	}

	return 0, false
}

func intOf(v any) int {
	f, _ := number(v)

	return int(f)
}

// updateUsage applies one SDK usage frame onto output["usage"], then recomputes the token total and cost. Counters the
// frame omits keep their previous value.
func updateUsage(output map[string]any, u SdkUsage, model map[string]any) UsageReport {
	usage := obj(output["usage"])
	if usage == nil {
		usage = map[string]any{}
		output["usage"] = usage
	}

	if u.InputTokens != nil {
		usage[keyInput] = *u.InputTokens
	}

	if u.OutputTokens != nil {
		usage[keyOutput] = *u.OutputTokens
	}

	if u.CacheReadInputTokens != nil {
		usage[keyCacheRead] = *u.CacheReadInputTokens
	}

	if u.CacheCreationInputTokens != nil {
		usage[keyCacheWrite] = *u.CacheCreationInputTokens
	}

	if u.CacheWrite1h != nil {
		usage["cacheWrite1h"] = *u.CacheWrite1h
	}
	// A subset of output tokens, never a separate addend in the total or in cost.
	if u.ThinkingTokens != nil {
		usage["reasoning"] = *u.ThinkingTokens
	}

	input, out := intOf(usage[keyInput]), intOf(usage[keyOutput])
	cacheRead, cacheWrite := intOf(usage[keyCacheRead]), intOf(usage[keyCacheWrite])
	usage["totalTokens"] = input + out + cacheRead + cacheWrite
	calculateCost(model, usage, input, out, cacheRead, cacheWrite)

	report := UsageReport{Reasoning: u.ThinkingTokens}
	if prompt := input + cacheRead + cacheWrite; prompt > 0 {
		report.CachePct = int(math.Round(float64(cacheRead) / float64(prompt) * percentScale))
	}

	return report
}

// calculateCost is pi-ai's calculateCost: per-million-token rates from the model's cost fields.
func calculateCost(model, usage map[string]any, input, out, cacheRead, cacheWrite int) {
	rates := obj(model["cost"])
	per := func(rate any, tokens int) float64 {
		r, _ := number(rate)

		return r / 1_000_000 * float64(tokens)
	}
	inputCost, outputCost := per(rates[keyInput], input), per(rates[keyOutput], out)
	cacheReadCost, cacheWriteCost := per(rates[keyCacheRead], cacheRead), per(rates[keyCacheWrite], cacheWrite)
	cost := map[string]any{
		keyInput: inputCost, keyOutput: outputCost, keyCacheRead: cacheReadCost, keyCacheWrite: cacheWriteCost,
		"total": inputCost + outputCost + cacheReadCost + cacheWriteCost,
	}
	usage["cost"] = cost
}

// Window groups of a [UsageLimit]: the five-hour window and the weekly ones.
const (
	// GroupSession is the five-hour window.
	GroupSession = "session"
	// GroupWeekly is a seven-day window, of all models or of one.
	GroupWeekly = "weekly"
)

// UsageLimit is one plan limit: Utilization is a percentage (0-100), ResetsAt a Unix time in seconds or 0 when unknown.
type UsageLimit struct {
	ID          string
	Label       string
	Group       string
	Model       string
	Utilization float64
	ResetsAt    int64
}

// UsageSnapshot is the plan's usage as one read of it gave it.
type UsageSnapshot struct {
	// Plan is the plan name ("Max", "Pro"), "" when unknown.
	Plan      string
	UpdatedAt int64
	Limits    []UsageLimit
}

// UsagePublisher is the optional Host surface that takes a usage snapshot. The host owns the wire format.
type UsagePublisher interface {
	PublishUsage(snapshot UsageSnapshot) error
}

// UsageFromReply builds a snapshot from a get_usage reply; ok is false when it has no windows.
func UsageFromReply(raw json.RawMessage, plan string, now time.Time) (UsageSnapshot, bool) {
	var r usageReply
	if json.Unmarshal(raw, &r) != nil || r.RateLimits == nil {
		return UsageSnapshot{}, false
	}

	s := UsageSnapshot{Plan: planLabel(plan), UpdatedAt: now.Unix()}
	add := func(limit UsageLimit, w *usageWindow) {
		if w == nil {
			return
		}

		limit.Utilization = w.Utilization
		if !w.ResetsAt.IsZero() {
			limit.ResetsAt = w.ResetsAt.Unix()
		}

		s.Limits = append(s.Limits, limit)
	}

	add(UsageLimit{ID: windowFiveHour, Label: "5h", Group: GroupSession}, r.RateLimits.FiveHour)
	add(UsageLimit{ID: windowSevenDay, Label: labelWeekly, Group: GroupWeekly}, r.RateLimits.SevenDay)

	for i := range r.RateLimits.ModelScoped {
		w := &r.RateLimits.ModelScoped[i]
		add(UsageLimit{ID: "model:" + w.DisplayName, Label: labelWeekly, Group: GroupWeekly, Model: w.DisplayName}, w)
	}

	return s, len(s.Limits) > 0
}

// UsageFromWindows builds a snapshot from a rate_limit_event's unified windows (utilization 0..1).
func UsageFromWindows(windows map[string]*UsageWindow, plan string, now time.Time) (UsageSnapshot, bool) {
	s := UsageSnapshot{Plan: planLabel(plan), UpdatedAt: now.Unix()}

	for _, name := range slices.Sorted(maps.Keys(windows)) {
		w := windows[name]
		if w == nil || w.Utilization == nil {
			continue
		}

		limit := UsageLimit{ID: name, Label: name, Group: GroupWeekly, Utilization: *w.Utilization * percentScale}
		switch name {
		case windowFiveHour:
			limit.Label, limit.Group = "5h", GroupSession
		case windowSevenDay:
			limit.Label = labelWeekly
		default:
			// Any other window keeps its own name as label and the weekly group.
		}

		if w.ResetsAt != nil {
			limit.ResetsAt = int64(*w.ResetsAt)
		}

		s.Limits = append(s.Limits, limit)
	}

	return s, len(s.Limits) > 0
}

func planLabel(plan string) string {
	if plan == "" {
		return ""
	}

	return strings.ToUpper(plan[:1]) + plan[1:]
}

// publishUsage hands a snapshot to a host that takes usage.
func (b *Bridge) publishUsage(host Host, s UsageSnapshot) {
	pub, ok := host.(UsagePublisher)
	if !ok {
		return
	}

	err := pub.PublishUsage(s)
	if err != nil {
		b.debugf("publish usage: %v", err)
	}
}

// provider.webTools: Claude Code's own WebSearch and WebFetch, shown to pi as calls of web_search and web_fetch. Claude
// Code runs the call itself; pi "runs" its tool, whose only work is to wait here for Claude Code's answer
// (AwaitWebTool). So pi renders and records an ordinary tool call and result, and a session rebuilt from pi's history
// carries them.
//
// Two things differ from a pi tool served over MCP, where Claude Code parks on the handler until pi answers:
//   - Claude Code does not wait for pi. Once it has its answer it starts the next
//     API message while pi is still handing the result back, so the frame loop
//     holds that message until pi's next request attaches a stream (holdForPi).
//   - Claude Code runs a message's tools in order and parks on an MCP call before
//     starting a web call that follows it. pi answers only once all of its tools
//     are done, so a web call it waited on there would never return: such a call
//     stays inside Claude Code, unseen by pi (piToolNameLocked).

// WebToolResult is Claude Code's answer to a web tool call.
type WebToolResult struct {
	Text    string
	IsError bool
}

// ErrNoWebCall is AwaitWebTool's answer for a call no live query made: another provider's model called the tool, or the
// query that made it has ended.
var ErrNoWebCall = errors.New("no Claude Code query is running this web tool call")

// webCall is one web tool call pi was handed. done closes once result is set.
type webCall struct {
	q      *QueryContext
	done   chan struct{}
	result WebToolResult
	// ended is set when the query went away before Claude Code answered.
	ended bool
}

// isWebToolLocked reports whether name is a Claude Code web tool of this query: the only names mapped to pi without the
// MCP prefix. The caller holds q.mu.
func (q *QueryContext) isWebToolLocked(name string) bool {
	_, ok := q.customToolNameToPi[name]

	return ok && !strings.HasPrefix(strings.ToLower(name), convert.MCPToolPrefix)
}

// isPiWebToolLocked reports whether name is the pi tool standing for a Claude Code web tool of this query.
func (q *QueryContext) isPiWebToolLocked(name string) bool {
	for sdkName, pi := range q.customToolNameToPi {
		if pi == name && q.isWebToolLocked(sdkName) {
			return true
		}
	}

	return false
}

// piToolNameLocked is the pi tool a tool_use block of API message msgID is shown to pi as; ok is false for a block pi
// must not see.
func (q *QueryContext) piToolNameLocked(msgID string, block map[string]any) (string, bool) {
	name := str(block[keyName])

	pi, ok := piToolNameFor(name, q.customToolNameToPi)
	if !ok {
		return "", false
	}

	if !q.isWebToolLocked(name) {
		q.piToolInMessage[msgID] = true

		return pi, true
	}

	id := str(block["id"])

	hidden, decided := q.hiddenWebCalls[id]
	if !decided {
		hidden = q.piToolInMessage[msgID]
		q.hiddenWebCalls[id] = hidden
	}

	return pi, !hidden
}

// expectWebCallsLocked registers the web calls of the message pi is about to be handed, so the pi tool finds them.
func (b *Bridge) expectWebCallsLocked(q *QueryContext) {
	b.webMu.Lock()
	defer b.webMu.Unlock()

	for _, raw := range q.blocksLocked() {
		block := obj(raw)

		id := str(block["id"])
		if block[keyType] != kindToolCall || id == "" || !q.isPiWebToolLocked(str(block[keyName])) {
			continue
		}

		if _, known := b.webCalls[id]; !known {
			b.webCalls[id] = &webCall{q: q, done: make(chan struct{})}
		}
	}
}

// answerWebCalls hands the tool results of a user frame to the web calls waiting on them.
func (b *Bridge) answerWebCalls(frame map[string]any) {
	for _, raw := range list(obj(frame[keyMessage])[keyContent]) {
		block := obj(raw)
		if block[keyType] != "tool_result" {
			continue
		}

		b.webMu.Lock()

		call := b.webCalls[str(block["tool_use_id"])]
		if call != nil && !call.answered() {
			call.result = WebToolResult{Text: toolResultText(block[keyContent]), IsError: typed[bool](block["is_error"])}
			close(call.done)
			b.debugf("web tool: Claude Code answered [%s]", str(block["tool_use_id"]))
		}
		b.webMu.Unlock()
	}
}

func (c *webCall) answered() bool {
	select {
	case <-c.done:
		return true
	default:
		return false
	}
}

// toolResultText flattens a tool_result's content (a string, or text blocks) to text.
func toolResultText(content any) string {
	if s, ok := content.(string); ok {
		return s
	}

	var parts []string

	for _, raw := range list(content) {
		if block := obj(raw); block[keyType] == kindText {
			parts = append(parts, str(block[kindText]))
		}
	}

	return strings.Join(parts, "\n")
}

// webCallCounts are q's web calls pi has not handed back yet, and how many of them Claude Code has not answered.
func (b *Bridge) webCallCounts(q *QueryContext) (unanswered, total int) {
	b.webMu.Lock()
	defer b.webMu.Unlock()

	for _, call := range b.webCalls {
		if call.q != q {
			continue
		}

		total++

		if !call.answered() {
			unanswered++
		}
	}

	return unanswered, total
}

// takeWebResults drops from results the ones pi hands back for q's web calls: Claude Code produced them itself, so no
// MCP handler waits for them.
func (b *Bridge) takeWebResults(q *QueryContext, results []convert.McpResult) []convert.McpResult {
	b.webMu.Lock()
	defer b.webMu.Unlock()

	kept := make([]convert.McpResult, 0, len(results))
	for _, r := range results {
		if call := b.webCalls[r.ToolCallID]; call != nil && call.q == q {
			delete(b.webCalls, r.ToolCallID)

			continue
		}

		kept = append(kept, r)
	}

	return kept
}

// endWebCalls settles q's web calls when its Claude Code process is going away: a pi tool still waiting is answered
// with reason, and nothing of q stays behind.
func (b *Bridge) endWebCalls(q *QueryContext, reason string) {
	b.webMu.Lock()
	defer b.webMu.Unlock()

	for id, call := range b.webCalls {
		if call.q != q {
			continue
		}

		if !call.answered() {
			call.result = WebToolResult{Text: reason, IsError: true}
			call.ended = true
			close(call.done)

			continue
		}

		delete(b.webCalls, id)
	}
}

// AwaitWebTool is the pi side of a web tool call: it returns what Claude Code answered the call toolCallID with,
// waiting for it if need be.
func (b *Bridge) AwaitWebTool(ctx context.Context, toolCallID string) (WebToolResult, error) {
	b.webMu.Lock()
	call := b.webCalls[toolCallID]
	b.webMu.Unlock()

	if call == nil {
		return WebToolResult{}, ErrNoWebCall
	}

	select {
	case <-call.done:
		b.webMu.Lock()
		if call.ended {
			delete(b.webCalls, toolCallID)
		}
		b.webMu.Unlock()

		return call.result, nil
	case <-ctx.Done():
		call.q.mu.Lock()
		abort := call.q.abort
		call.q.mu.Unlock()

		if abort != nil {
			b.debugf("web tool: pi gave up on [%s], aborting its query", toolCallID)
			abort()
		}

		return WebToolResult{}, ctx.Err()
	}
}

// piHoldChannel returns the channel released when pi's next request attaches a stream, and whether the frame loop must
// wait on it: pi has no stream yet, the query lives, and every web call is answered.
func (b *Bridge) piHoldChannel(q *QueryContext) (hold chan struct{}, waiting bool) {
	q.mu.Lock()

	waiting = q.currentPiStream == nil && !q.abandoned
	if waiting && q.hold == nil {
		q.hold = make(chan struct{})
	}

	hold = q.hold
	q.mu.Unlock()

	if !waiting {
		return nil, false
	}

	if unanswered, total := b.webCallCounts(q); total == 0 || unanswered > 0 {
		return nil, false
	}

	return hold, true
}

// holdsFrame reports whether frame is new content that must wait for pi: not a nested frame and not a late echo of a
// message pi already has.
func holdsFrame(q *QueryContext, frame map[string]any) bool {
	switch str(frame[keyType]) {
	case kindResult:
		return true
	case kindStreamEvent:
		return topLevel(frame)
	case kindAssistant:
		q.mu.Lock()
		step := q.assistantSteps[str(obj(frame[keyMessage])["id"])]
		late := step != nil && step.emitted != nil
		q.mu.Unlock()

		return topLevel(frame) && !late
	default:
		return false
	}
}

// holdForPi keeps the frame loop from reading past the point pi has caught up with.
func (b *Bridge) holdForPi(ctx context.Context, q *QueryContext, frame map[string]any) {
	if !holdsFrame(q, frame) {
		return
	}

	held := false

	for ctx.Err() == nil {
		hold, waiting := b.piHoldChannel(q)
		if !waiting {
			break
		}

		if !held {
			held = true

			b.debugf("web tool: holding Claude Code's next %s until pi returns the web tool result", str(frame[keyType]))
		}

		select {
		case <-hold:
		case <-ctx.Done():
		}
	}

	if held {
		b.debugf("web tool: released, aborted=%t", ctx.Err() != nil)
	}
}

// releaseHoldLocked wakes a frame loop waiting in holdForPi. The caller holds q.mu.
func (q *QueryContext) releaseHoldLocked() {
	if q.hold != nil {
		close(q.hold)
		q.hold = nil
	}
}

// HasWebCall reports whether a live query handed pi the web call toolCallID, so its result will come from Claude Code.
func (b *Bridge) HasWebCall(toolCallID string) bool {
	b.webMu.Lock()
	defer b.webMu.Unlock()

	_, ok := b.webCalls[toolCallID]

	return ok
}

// Frame and message kinds, the values of a "type" or "role" field.
const (
	kindUser         = "user"
	kindAssistant    = "assistant"
	kindResult       = "result"
	kindStreamEvent  = "stream_event"
	kindError        = "error"
	kindText         = "text"
	kindThinking     = "thinking"
	kindToolUse      = "tool_use"
	kindToolUseCamel = "toolUse"
	kindToolCall     = "toolCall"
	kindToolResult   = "toolResult"
)

// Field names that recur across frames, messages and usage tables.
const (
	keyType              = "type"
	keyReason            = "reason"
	keyDelta             = "delta"
	keyContent           = "content"
	keyModel             = "model"
	keyMessage           = "message"
	keyInput             = "input"
	keyOutput            = "output"
	keyCacheRead         = "cacheRead"
	keyCacheWrite        = "cacheWrite"
	keyArguments         = "arguments"
	keyThinkingSignature = "thinkingSignature"
	keyPath              = "path"
	keyCwd               = "cwd"
	keyCCSessionID       = "ccSessionId"
	keyFilePath          = "file_path"
	keyPromptDigest      = "promptDigest"
	keyName              = "name"
)

// Stop reasons, result subtypes and other values that recur.
const (
	stopAborted    = "aborted"
	stopLength     = "length"
	stopStop       = "stop"
	valueNone      = "none"
	valueUnknown   = "unknown"
	modelSynthetic = "<synthetic>"
	subtypeOK      = "success"
	eventDone      = "done"
	effortMax      = "max"
	effortHigh     = "high"
	effortLow      = "low"
	effortMedium   = "medium"
)

// Names of the rate-limit windows and their labels.
const (
	windowFiveHour = "five_hour"
	windowSevenDay = "seven_day"
	labelWeekly    = "Weekly"
)
