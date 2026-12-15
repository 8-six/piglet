package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"runtime/debug"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccproto"
)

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

// consumeQuery reads client's frames until the query ends and maps them to pi events on q.currentPiStream. Per turn,
// Claude Code sends stream_events (deltas) then an assistant message (completed blocks). On a tool_use the stream
// processors end the pi stream and the MCP handler parks Claude Code until pi delivers the result. ctx cancelled is an
// abort. It never panics: a panic is a Failure.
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

// nextFrame waits for the next frame. It reports false when the loop must end: the call was aborted, or the frames
// closed, in which case a failed exit is recorded on res.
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

// awaitExit waits for the process to exit once its frames ended. A nil return is a clean exit or an abort. The error
// carries the exit text and the stderr tail, once.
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
	// once a turn ended on a tool call. A replay acknowledgement (tapRecording) clears a queued steer even after its
	// turn's stream ended; it marks incorporation, not completion: the steer's MCP calls still need stdin until the
	// following result.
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
	// A result ends a turn, not necessarily the query: steers not yet replayed can still start a later turn. Nothing
	// else closes Claude Code's stdin.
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
	// Only while the turn's stream is open: once ended, turnOutput is the
	// message pi already recorded.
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
		// A completed echo can trail tool-result delivery. tapRecording recorded it for its original step; it is never
		// rendered again into the new pi stream.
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
		// Prompt and tool-result echoes carry no content events; replay
		// acknowledgements were handled above the gate.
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
