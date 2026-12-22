package bridge

import (
	"context"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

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
		assistantSteps: map[string]*assistantStep{},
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
