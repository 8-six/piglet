package agents

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestKeysAreTakenExceptCtrlCAndGarbage(t *testing.T) {
	v := opened()

	if _, taken := v.Key("\x03"); taken {
		t.Error("ctrl+c reaches PiG")
	}

	if _, taken := v.Key("\x1b[B"); !taken {
		t.Error("down is ours")
	}
}

func TestClickIgnoresOutOfRangeAndOpenPages(t *testing.T) {
	v := opened()
	v.Click(-1)
	v.Click(99)

	if v.Detailed() {
		t.Error("a click outside the rows opens nothing")
	}

	v.Click(1)
	v.Click(3)

	if v.Cursor != 1 {
		t.Errorf("a click on an open page does not move the focus, cursor %d", v.Cursor)
	}
}

func TestQLeavesOneLevelLikeEsc(t *testing.T) {
	v := opened()
	v.Key("\r")

	if act, _ := v.Key("q"); act != None || v.Detailed() {
		t.Errorf("q on a page goes back: %v %v", act, v.Detailed())
	}

	if act, _ := v.Key("q"); act != Close {
		t.Errorf("q on the list closes: %v", act)
	}
}

func TestDetailPageScrollsWithKeysAndLeftGoesBack(t *testing.T) {
	v := opened()
	v.Data.Runs[0].Report = strings.Repeat("line of the report\n", 40)
	v.Key("\r")
	v.Render(style.Palette{}, area(120, 14), -1)

	v.Key("\x1b[B")

	if v.Offset() != 1 {
		t.Errorf("down scrolls the page by a row, offset %d", v.Offset())
	}

	v.Key("\x1b[D")

	if v.Detailed() {
		t.Error("left leaves the page")
	}
}

func TestFooterHintsFollowTheFocusedItem(t *testing.T) {
	v := opened()

	text := plain(v.Render(style.Palette{}, area(120, 40), -1))

	if !strings.Contains(text, "x stop") || strings.Contains(text, "m switch") {
		t.Errorf("a live run offers stop only\n%s", text)
	}

	v.Key("\x1b[B")

	text = plain(v.Render(style.Palette{}, area(120, 40), -1))

	if strings.Contains(text, "x stop") || strings.Contains(text, "m switch") {
		t.Errorf("a finished run offers neither\n%s", text)
	}

	v.Key("\x1b[B")

	if text := plain(v.Render(style.Palette{}, area(120, 40), -1)); !strings.Contains(text, "m switch mode") {
		t.Errorf("a primary mode offers switch\n%s", text)
	}
}

func TestEnterOpensTheRunAndEscGoesBackOneLevel(t *testing.T) {
	v := opened()
	v.Key("\r")

	text := plain(v.Render(style.Palette{}, area(120, 40), -1))
	wants := []string{"explore-2 (explore)", "3 turns", "12.3k context", "Task", "Report", "No report yet.", "esc back"}

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q\n%s", want, text)
		}
	}

	if act, _ := v.Key("\x1b"); act != None || v.Detailed() {
		t.Errorf("first esc goes back: %v %v", act, v.Detailed())
	}

	if act, _ := v.Key("\x1b"); act != Close {
		t.Errorf("second esc closes: %v", act)
	}
}

func TestActionsActOnlyWhereTheyCan(t *testing.T) {
	v := opened()

	if act, _ := v.Key("m"); act != None {
		t.Error("m on a run does nothing")
	}

	if act, _ := v.Key("x"); act != StopRun || v.Target() != "explore-2" {
		t.Errorf("x on a running run: %v %q", act, v.Target())
	}

	v.Key("\x1b[B")

	if act, _ := v.Key("x"); act != None {
		t.Error("x on a finished run does nothing")
	}

	v.Key("\x1b[B")

	if act, _ := v.Key("m"); act != SwitchMode || v.Target() != "plan" {
		t.Errorf("m on a primary mode: %v %q", act, v.Target())
	}

	v.Key("\x1b[B")

	if act, _ := v.Key("m"); act != None {
		t.Error("m on a subagent mode does nothing")
	}
}
