package bridge

import (
	"reflect"
	"testing"
)

func TestReplayParallelToolTurn(t *testing.T) {
	t.Run("keeps every parallel call, in emission order", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		q, _ := newStreamContext("read")
		replayFrames(t, b, q, fixtureDir+"parallel-tools.jsonl")

		calls := blocksOfType(q, "toolCall")
		if len(calls) < 2 {
			t.Fatalf("expected a parallel batch, got %d", len(calls))
		}

		ids := make([]string, 0, len(calls))

		seen := map[string]bool{}

		for _, c := range calls {
			id := c["id"].(string)
			ids = append(ids, id)
			seen[id] = true

			if c["name"] != "read" {
				t.Errorf("name = %v", c["name"])
			}
		}

		if !reflect.DeepEqual(q.turnToolCallIDs, ids) {
			t.Errorf("routing ids %v != emitted %v", q.turnToolCallIDs, ids)
		}

		if len(seen) != len(calls) {
			t.Error("duplicate ids")
		}
	})

	t.Run("leaves nothing unmapped when the served tool list is empty", func(t *testing.T) {
		b, _, _ := newTestBridge(t, false)
		q, _ := newStreamContext()
		replayFrames(t, b, q, fixtureDir+"parallel-tools.jsonl")

		if n := len(blocksOfType(q, "toolCall")); n != 0 || q.turnSawToolCall {
			t.Errorf("tool calls = %d, sawToolCall = %v", n, q.turnSawToolCall)
		}
	})
}
