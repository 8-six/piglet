package frontend

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestWorkingRowFollowsTheDock(t *testing.T) {
	s := &session{}
	if s.workingRow() != "" {
		t.Fatal("an idle dock drew a working row")
	}

	s.dock = nodes{{id: "w", node: fe.Working{Kind: fe.WorkingCompaction, Message: "Compacting\n  context"}}}

	if got := ansi.Strip(s.workingRow()); !strings.Contains(got, "Compacting context") {
		t.Errorf("working row = %q, want PiG's message on one line", got)
	}
}
