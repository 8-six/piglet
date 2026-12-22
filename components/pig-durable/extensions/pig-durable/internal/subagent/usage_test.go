package subagent

import (
	"reflect"
	"testing"
)

// reply is a child's message_end event for a message of role with usage; a nil usage leaves it out.
func reply(role string, usage map[string]any) map[string]any {
	message := map[string]any{"role": role, "provider": "anthropic", "model": "claude-x"}
	if usage != nil {
		message["usage"] = usage
	}

	return map[string]any{"type": "message_end", schemaMessage: message}
}

func TestUsageRecord_Totals(t *testing.T) {
	t.Parallel()

	const assistant, input, cost, total = "assistant", "input", "cost", "total"

	used := map[string]any{
		input: float64(1200), "output": float64(80), "cacheRead": float64(0), "cacheWrite": float64(0),
		"totalTokens": float64(1280), cost: map[string]any{total: 0.0042},
	}
	costOnly := map[string]any{input: float64(0), cost: map[string]any{total: 0.01}}
	unused := map[string]any{input: float64(0), cost: map[string]any{total: 0.0}}

	cases := []struct {
		name  string
		event map[string]any
		want  map[string]any
	}{
		{name: "assistant reply", event: reply(assistant, used), want: used},
		{name: "cost only", event: reply(assistant, costOnly), want: costOnly},
		{name: "user message", event: reply("user", used)},
		{name: "nothing used", event: reply(assistant, unused)},
		{name: "no usage", event: reply(assistant, nil)},
		{name: "no message", event: map[string]any{"type": "message_end"}},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()

			got, ok := usageRecord(tc.event, "general-1")
			if ok != (tc.want != nil) {
				t.Fatalf("usageRecord() ok = %v, want %v", ok, tc.want != nil)
			}

			if !ok {
				return
			}

			if got.Kind != usageKind || got.Provider != "anthropic" || got.Model != "claude-x" || got.Note != "general-1" {
				t.Errorf("usageRecord() = %+v", got)
			}

			if !reflect.DeepEqual(got.Usage, tc.want) {
				t.Errorf("usage = %v, want %v", got.Usage, tc.want)
			}
		})
	}
}
