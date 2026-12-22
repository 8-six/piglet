package trufflecore

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/truffle-core/internal/stats"
)

func TestKept_DropsWhatTheCompactionReplaced(t *testing.T) {
	t.Parallel()

	live, summary := kept([]sdk.BranchEntry{
		{ID: "1"}, {ID: "2"}, {ID: "c", Type: "compaction", Content: "sum", FirstKeptEntryID: "2"}, {ID: "3"},
	})
	if summary != "sum" || len(live) != 2 || live[0].ID != "2" || live[1].ID != "3" {
		t.Errorf("kept = %+v %q", live, summary)
	}
}

func TestBuildContext_ScalesMessagesToTheCount(t *testing.T) {
	t.Parallel()

	file := buildContext(report{Window: 100_000, Used: 1000, Known: true}, []sdk.BranchEntry{
		{Role: roleUser, Content: "hello there"}, {Role: stats.RoleAssistant, Content: "hi"},
	})

	total := 0
	for _, c := range file.Categories {
		total += c.Tokens
	}

	if total < 999 || total > 1001 || file.Estimated || file.Buffer != 100_000/reserveShare {
		t.Errorf("file = %+v, total %d", file, total)
	}
}
