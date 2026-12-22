package bridge

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
)

func TestImportHistory_CutsOnlyBetweenToolPairs(t *testing.T) {
	session, err := ccsession.Create(ccsession.Options{ProjectPath: t.TempDir(), ClaudeDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}

	call := map[string]any{"type": "toolCall", "id": "t1", "name": "read"}

	recorded, err := ImportHistory(session, []map[string]any{
		user("go"),
		{"role": "assistant", "content": []any{call}},
		{"role": "toolResult", "toolCallId": "t1", "content": "ok"},
		{"role": "assistant", "content": []any{map[string]any{"type": "text", "text": "done"}}},
	}, nil, nil, nil)
	if err != nil {
		t.Fatal(err)
	}

	want := []bool{true, false, true, true}
	for i, c := range recorded.Cuttable {
		if c != want[i] || recorded.UUIDs[i] == "" {
			t.Errorf("slot %d: cuttable %v, uuid %q", i, c, recorded.UUIDs[i])
		}
	}

	if len(session.Records()) != 4 {
		t.Errorf("records = %d", len(session.Records()))
	}
}

func TestUpdatePendingTools_TracksOpenCalls(t *testing.T) {
	pending := map[string]struct{}{}
	call := func(id string) map[string]any { return map[string]any{"type": "toolCall", "id": id} }

	updatePendingTools(pending, map[string]any{"role": "assistant", "content": []any{call("a"), call("b")}})
	updatePendingTools(pending, map[string]any{"role": "toolResult", "toolCallId": "a"})

	if _, ok := pending["b"]; !ok || len(pending) != 1 {
		t.Errorf("pending = %v", pending)
	}

	updatePendingTools(pending, map[string]any{"role": "assistant", "content": []any{map[string]any{"type": "text"}}})

	if len(pending) != 0 {
		t.Errorf("a new assistant message kept %v", pending)
	}
}
