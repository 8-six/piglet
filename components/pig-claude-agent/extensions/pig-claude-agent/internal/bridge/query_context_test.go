package bridge

import (
	"slices"
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

func TestQueryContext_SteersKeepWriteOrder(t *testing.T) {
	q := newQueryContext()
	for _, u := range []string{"a", "b", "c"} {
		q.addPendingSteer(u)
	}

	if !q.removePendingSteer("b") || q.removePendingSteer("b") || !slices.Equal(q.pendingSteerUUIDs, []string{"a", "c"}) {
		t.Errorf("steers = %v", q.pendingSteerUUIDs)
	}
}

func TestQueryContext_ReleaseAnswersEveryHandler(t *testing.T) {
	q := newQueryContext()

	var got convert.McpResult

	q.pendingToolCalls["a"] = PendingToolCall{Resolve: func(r convert.McpResult) { got = r }}
	q.pendingResults["b"] = convert.McpResult{}
	q.releasePendingToolCalls("gone")

	if len(got.Content) != 1 || got.Content[0]["text"] != "gone" || len(q.pendingResults) != 0 {
		t.Errorf("released = %+v", got)
	}
}

func TestNewAssistantOutput_SetsOnlyWhatIsGiven(t *testing.T) {
	model := map[string]any{"id": "m", "provider": "claude"}

	out := newAssistantOutput(model, "", "stop", "")
	if len(list(out["content"])) != 0 || out["model"] != "m" || out["errorMessage"] != nil {
		t.Errorf("empty = %v", out)
	}

	out = newAssistantOutput(model, "t", "error", "e")
	if len(list(out["content"])) != 1 || out["errorMessage"] != "e" {
		t.Errorf("filled = %v", out)
	}
}
