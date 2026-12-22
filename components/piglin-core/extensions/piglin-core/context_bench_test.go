package piglincore

import (
	"strconv"
	"strings"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// The work of one live file write that grows with the session.
func BenchmarkWriteWork(b *testing.B) {
	body := strings.Repeat("a line of tool output\n", 180) // about 4 KB
	branch := make([]sdk.BranchEntry, 0, 2000)

	for i := range 500 {
		id := strconv.Itoa(i)
		branch = append(branch,
			sdk.BranchEntry{Type: "message", Role: roleUser, Content: "please look at file " + id},
			sdk.BranchEntry{Type: "message", Role: "assistant", ToolCalls: []sdk.ToolCallInfo{{ID: id, Name: "read"}}},
			sdk.BranchEntry{Type: "message", Role: "toolResult", ToolCallID: id, ToolName: "read", Content: body},
			sdk.BranchEntry{Type: "message", Role: "assistant", Content: "Read file " + id + "."},
		)
	}

	for b.Loop() {
		r := report{Window: 1_000_000}
		r.Totals, r.Calls = branchTotals(branch)

		buildContext(r, branch)
	}
}
