package crushproviderclaude

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/bridge"
)

type recordingBus struct{ sent []any }

func (r *recordingBus) Emit(_ string, data any) error {
	r.sent = append(r.sent, data)

	return nil
}

// A call no Claude Code query made is crush-web-tools' to run, so the answer says it is not handled.
func TestAnswerWebAskLeavesUnknownCallsToCrushWebTools(t *testing.T) {
	bus := &recordingBus{}

	err := answerWebAsk(bus, bridge.New(bridge.Deps{}), "call_1")
	if err != nil {
		t.Fatal(err)
	}

	if len(bus.sent) != 1 || bus.sent[0] != (webAnswer{ToolCallID: "call_1"}) {
		t.Errorf("sent = %+v", bus.sent)
	}
}

func TestAskedIDReadsAMapOrAStruct(t *testing.T) {
	if got := askedID(map[string]any{"toolCallId": "c1"}); got != "c1" {
		t.Errorf("map: %q", got)
	}

	if got := askedID(struct {
		ToolCallID string `json:"toolCallId"`
	}{"c2"}); got != "c2" {
		t.Errorf("struct: %q", got)
	}
}
