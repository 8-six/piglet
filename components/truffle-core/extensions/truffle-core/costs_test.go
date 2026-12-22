package trufflecore

import (
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/truffle-core/internal/stats"
)

func TestCostRows_SaysWhenTheModelIsBilledByPlan(t *testing.T) {
	t.Parallel()

	got := strings.Join(costRows(nil, report{}, 60), "\n")
	if !strings.Contains(got, "by plan") {
		t.Errorf("rows = %s", got)
	}

	if extraLabel("subagent") != "Subagents" || !strings.Contains(extraText(stats.Extra{Calls: 2, Cost: 1}), "$1.00") {
		t.Error("extra usage reads wrong")
	}
}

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
