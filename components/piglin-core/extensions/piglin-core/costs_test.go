package piglincore

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/piglin-core/internal/stats"
)

func TestBranchTotals_SumsAssistantUsage(t *testing.T) {
	t.Parallel()

	totals, calls := branchTotals([]sdk.BranchEntry{
		{
			Role: stats.RoleAssistant, Usage: &sdk.UsageInfo{Input: 3, Output: 4},
			ToolCalls: []sdk.ToolCallInfo{{Name: "read"}},
		},
		{Role: roleUser},
	})
	if totals.Input != 3 || totals.Output != 4 || totals.Messages != 1 || calls["read"] != 1 {
		t.Errorf("totals = %+v %v", totals, calls)
	}
}
