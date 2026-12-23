package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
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

func TestAskKey_ScrollsTheChange(t *testing.T) {
	s, _ := testSession(t)
	s.rows = 15
	n := fe.Selector{
		Title: "Allow write? a.txt (rule write)", Description: strings.Repeat("1  x\n", 30), Selected: "y",
		Items: []fe.SelectorItem{{ID: "y", Label: "Allow"}, {ID: "n", Label: "Deny"}},
	}
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "ask", Node: n})
	_ = s.paint()

	if !s.pickerInput("\x1b[6~") || s.askBody.Top == 0 {
		t.Errorf("body = %+v", s.askBody)
	}

	_ = s.paint()

	text := ansi.Strip(strings.Join(s.painted, "\n"))
	for _, want := range []string{"a.txt", "Do you want to proceed?", "1. Yes", "2. No", "pgup/pgdn"} {
		if !strings.Contains(text, want) {
			t.Errorf("the screen lacks %q:\n%s", want, text)
		}
	}
}

func TestWaitingBlock_HasNoBlankRowsOnAShortTerminal(t *testing.T) {
	s, _ := testSession(t)
	w := dialog.Waiting{Title: "T", Rows: []string{"a", "b"}, List: &dialog.ListHit{Top: 1}}

	s.rows = 30
	if b := s.waitingBlock(w, 40); len(b.Lines) != 6 || b.List.Top != 3 {
		t.Errorf("tall: %d lines, the list at %d", len(b.Lines), b.List.Top)
	}

	s.rows = 15
	if b := s.waitingBlock(w, 40); len(b.Lines) != 4 || b.List.Top != 2 {
		t.Errorf("short: %d lines, the list at %d", len(b.Lines), b.List.Top)
	}
}
