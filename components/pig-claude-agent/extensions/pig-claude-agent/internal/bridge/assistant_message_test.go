package bridge

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func openQuery() *QueryContext {
	q := newQueryContext()
	q.resetTurnState(map[string]any{"id": "m"})
	q.currentPiStream = sdk.CreateAssistantMessageEventStream()
	q.customToolNameToPi = map[string]string{"mcp__custom-tools__read": "read"}

	return q
}

func TestBridge_FallbackMessageFillsTheStream(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	q := openQuery()
	stream := q.currentPiStream

	b.processAssistantMessage(q, map[string]any{"message": map[string]any{"id": "a", "content": []any{
		map[string]any{"type": "text", "text": "hello"},
		map[string]any{"type": "tool_use", "id": "t", "name": "mcp__custom-tools__read", "input": map[string]any{}},
	}}})

	got := stream.Result()
	if got["stopReason"] != "toolUse" || len(list(got["content"])) != 2 {
		t.Errorf("result = %v", got)
	}
}

func TestBridge_SyntheticMessagesEmitNoEvents(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	q := openQuery()

	b.processAssistantMessage(q, map[string]any{"message": map[string]any{
		"model": "<synthetic>", "content": []any{map[string]any{"type": "text", "text": "API Error"}},
	}})

	if len(q.blocksLocked()) != 1 || q.turnStarted || q.currentPiStream == nil {
		t.Errorf("blocks = %v", q.blocksLocked())
	}

	q.turnSawStreamEvent = true
	q.turnStreamMessageID = "a"

	if b.acceptFallbackLocked(q, "a") || b.acceptFallbackLocked(q, "") || !b.acceptFallbackLocked(q, "b") {
		t.Error("the fallback gate is wrong")
	}
}
