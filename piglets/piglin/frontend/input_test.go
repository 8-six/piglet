package frontend

import (
	"slices"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestHandleInput_ShortcutsAndNewline(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "a")

	if !s.HandleInput("\x1b[13;2u") || len(h.edits) != 1 {
		t.Fatalf("shift+enter: %+v", h.edits)
	}

	if s.HandleInput("x") {
		t.Error("a letter did not go to PiG")
	}

	if s.typedAt.IsZero() {
		t.Error("typing was not noted")
	}

	if !s.HandleInput("\x1b[<0;1;1M") {
		t.Error("a mouse report went to PiG")
	}
}

func TestHandleInput_LeavesDockedOverlaysAlone(t *testing.T) {
	s, h := testSession(t)
	s.overlay.apply(fe.Op{Kind: fe.Insert, ID: "o", Node: fe.Overlay{Anchor: dockedAnchor}})

	if s.HandleInput("\r") || len(h.sent) != 0 {
		t.Error("a docked component lost its key")
	}
}

func TestFocusedCardKey_SpaceTogglesOnlyRightAfterTheClick(t *testing.T) {
	s, h := testSession(t)
	withEditor(s, "")
	s.mouse.focusedCard = "a"

	if !s.focusedCardKey(" ") || s.focusedCardKey("x") || s.mouse.focusedCard != "" {
		t.Error("focus is wrong")
	}

	if !s.escapeCtrlU(legacyEscapeCtrlU, fe.Editor{Text: "abc", Cursor: 3}) || s.escapeCtrlU("x", fe.Editor{}) {
		t.Error("escape ctrl+u is wrong")
	}

	if !slices.ContainsFunc(h.edits, func(e fe.Edit) bool { return e.Text == "" }) {
		t.Errorf("edits = %+v", h.edits)
	}
}

func TestHandleInput_KeepsStartupLinesOutUntilPiGIsReady(t *testing.T) {
	s, _ := testSession(t)
	banner := func(id string) {
		s.chat.Apply(fe.Op{Kind: fe.Insert, ID: id, Node: fe.Lines{Lines: []string{"PiG can explain its own features"}}})
	}

	s.dock.apply(fe.Op{Kind: fe.Insert, Region: fe.RegionDock, ID: "e", Node: fe.Editor{}})
	banner("a")
	s.HandleInput("x")
	banner("b")

	if s.chat.Started() {
		t.Error("a startup line shows after an early key")
	}

	s.dock.apply(fe.Op{Kind: fe.Update, Region: fe.RegionDock, ID: "e", Node: fe.Editor{Sendable: true}})
	s.HandleInput("x")

	if s.chat.Started() {
		t.Error("the startup lines show once PiG is ready")
	}

	banner("c")

	if !s.chat.Started() {
		t.Error("a later line is hidden")
	}
}
