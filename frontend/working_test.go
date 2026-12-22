package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestWorkingRow_LabelOrPiGsMessage(t *testing.T) {
	s, _ := testSession(t)

	if s.workingRow() != "" || s.needsAnimation() {
		t.Fatal("an idle session works")
	}

	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "w", Node: fe.Working{Kind: fe.WorkingKind("other"), Message: " a \n b "}})

	if got := ansi.Strip(s.workingRow()); !strings.Contains(got, "a b") {
		t.Errorf("row = %q", got)
	}

	if !s.needsAnimation() {
		t.Error("work does not animate")
	}

	s.suspended = true
	s.syncAnimation()

	if s.animating {
		t.Error("a suspended session animates")
	}
}
