package bridge

import (
	"context"
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/ccproto"
	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/convert"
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

// QueryContext is the state of one query.
//
// mu guards every field except historyStale (guarded by Bridge.mu) and piSessionID (read-only once registered).
type QueryContext struct {
	mu sync.Mutex

	// Query-scoped.
	activeQuery     ccproto.Client
	currentPiStream *sdk.ModelEventStream
	// model is the model the query started with, used for cost and logs.
	model map[string]any
	// customToolNameToPi maps the SDK's tool names to pi's for this query.
	customToolNameToPi map[string]string
	// completedStreams are the streams that got their terminal event (markStreamComplete).
	completedStreams map[*sdk.ModelEventStream]struct{}
	// heldRateLimit arrives after message_stop, so the next call reports it.
	heldRateLimit    *RateLimitInfo
	pendingToolCalls map[string]PendingToolCall
	pendingResults   map[string]convert.McpResult
	// turnToolCallIDs are the tool_use ids emitted this turn; they route a delivered result to the owning query.
	turnToolCallIDs []string
	// promptStream is how steers reach CC mid-turn.
	promptStream *PromptStream
	// pendingSteerUUIDs are steers not yet in a turn, oldest first.
	pendingSteerUUIDs []string

	// recording is this query's live coverage of pi's history.
	recording *LiveRecording
	// assistantSteps are the SDK blocks by API message id. They survive resetTurnState.
	assistantSteps         map[string]*assistantStep
	lastAssistantMessageID string
	turnAssistantIDs       []string
	turnEmissionRecorded   bool
	// turnOpener is the input that opens the next turn, cleared by its first output.
	turnOpener string
	sawResult  bool
	// commitRecording saves progress before the query ends; nil until it starts.
	commitRecording func(dirty bool)
	// bindRunSignal binds a later run's cancellation to this query. ctx may be nil.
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
	// abandoned: the query was discarded and must not touch its replacement's session or stream.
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
	// turnFallbackMessageID is the id of the non-streaming fallback being delivered.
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

// newAssistantOutput is an empty assistant message for model, with text and errorMessage when given.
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
