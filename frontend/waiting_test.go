package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestWaiting_PermissionThenReason(t *testing.T) {
	s, _ := testSession(t)

	if s.waitingNow() || s.waitingTool() != "" {
		t.Fatal("an empty dock waits")
	}

	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "ask", Node: fe.Selector{
		Title: "Allow bash? git push (rule bash git *)", Selected: "y", Items: []fe.SelectorItem{{ID: "y", Label: "Yes"}},
	}})

	w, ok := s.waiting(80)
	if !ok || s.waitingTool() != "bash" || s.lastAsk.Subject != "git push" {
		t.Fatalf("ask = %+v", s.lastAsk)
	}

	block := s.waitingBlock(w, 84)
	if !block.Docked || !strings.Contains(ansi.Strip(strings.Join(block.Lines, "\n")), "git push") {
		t.Errorf("block = %q", block.Lines)
	}
}

func TestReasonLines_ReadTheTypedReason(t *testing.T) {
	s, _ := testSession(t)
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "why", Node: fe.Lines{Lines: []string{"Why deny this bash call?", "> no"}}})

	tool, text, ok := s.reasonLines()
	if !ok || tool != "bash" || text != "no" || !s.waitingNow() || s.waitingTool() != "bash" {
		t.Errorf("reason = %q %q", tool, text)
	}
}
