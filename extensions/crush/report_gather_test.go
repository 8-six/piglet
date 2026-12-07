package crush

import (
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

func TestBranchTotalsSumAssistantUsageAndCountCalls(t *testing.T) {
	branch := []sdk.BranchEntry{
		{Role: "user", Usage: &sdk.UsageInfo{Input: 999}},
		{
			Role: "assistant", Usage: &sdk.UsageInfo{Input: 10, Output: 5, CacheRead: 100, CacheWrite: 2},
			ToolCalls: []sdk.ToolCallInfo{{Name: "read"}, {Name: "bash"}},
		},
		{Role: "assistant", Usage: &sdk.UsageInfo{Input: 1, Output: 1}, ToolCalls: []sdk.ToolCallInfo{{Name: "read"}}},
		{Role: "assistant"},
	}

	totals, calls := branchTotals(branch)

	if want := (stats.Totals{Input: 11, Output: 6, CacheRead: 100, CacheWrite: 2, Messages: 2}); totals != want {
		t.Errorf("totals = %+v, want %+v", totals, want)
	}

	if calls["read"] != 2 || calls["bash"] != 1 || len(calls) != 2 {
		t.Errorf("calls = %v", calls)
	}
}

func TestUsageOf(t *testing.T) {
	tokens := 1234

	tests := []struct {
		name       string
		usage      *sdk.ContextUsage
		wantWindow int
		wantUsed   int
		wantKnown  bool
	}{
		{"no usage", nil, 0, 0, false},
		{"count unknown", &sdk.ContextUsage{ContextWindow: 200}, 200, 0, false},
		{"known", &sdk.ContextUsage{ContextWindow: 200, Tokens: &tokens}, 200, 1234, true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			window, used, known := usageOf(tt.usage)
			if window != tt.wantWindow || used != tt.wantUsed || known != tt.wantKnown {
				t.Errorf("usageOf = %d, %d, %v; want %d, %d, %v", window, used, known, tt.wantWindow, tt.wantUsed, tt.wantKnown)
			}
		})
	}
}
