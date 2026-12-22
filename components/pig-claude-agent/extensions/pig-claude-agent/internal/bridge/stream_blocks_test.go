package bridge

import "testing"

func TestQueryContext_Blocks(t *testing.T) {
	q := newQueryContext()
	q.resetTurnState(map[string]any{})

	q.addBlockLocked(map[string]any{"type": "text"})
	index := q.addBlockLocked(map[string]any{"type": "toolCall", "id": "t", "index": 1.0})

	if at, block := q.findBlockLocked(1.0); at != index || block["id"] != "t" || !q.sawToolCallLocked() {
		t.Errorf("block = %d %v", at, block)
	}

	if at, block := q.findBlockLocked(7.0); at != -1 || block != nil {
		t.Errorf("missing block = %d %v", at, block)
	}
}

func TestBridge_DropsTheUnfinishedBlocksOfAStream(t *testing.T) {
	b := New(Deps{AgentDir: t.TempDir()})
	q := newQueryContext()
	q.resetTurnState(map[string]any{})
	q.addBlockLocked(map[string]any{"type": "text"})
	q.addBlockLocked(map[string]any{"type": "toolCall", "id": "open", "index": 1.0})

	b.dropUnfinishedStreamBlocksLocked(q, "test")

	if len(q.blocksLocked()) != 1 || q.turnSawToolCall {
		t.Errorf("blocks = %v", q.blocksLocked())
	}

	q.turnStreamBlockStart, q.turnStreamOpen = 0, true
	b.dropAbandonedStreamBlocksLocked(q, "test")

	if len(q.blocksLocked()) != 0 || q.turnStreamOpen {
		t.Errorf("after abandon = %v", q.blocksLocked())
	}
}
