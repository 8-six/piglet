package checkpoints

import (
	"strings"
	"testing"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestKeysAreTakenExceptCtrlC(t *testing.T) {
	v := opened(sample())

	if _, taken := v.Key("\x03"); taken {
		t.Error("ctrl+c reaches PiG")
	}

	if _, taken := v.Key("\x1b[B"); !taken {
		t.Error("down is ours")
	}
}

func TestClickIgnoresOutOfRangeAndOpenPages(t *testing.T) {
	v := opened(sample())
	v.Click(-1)
	v.Click(99)

	if v.Detailed() {
		t.Error("a click outside the rows opens nothing")
	}

	v.Click(1)
	v.Click(2)

	if v.Cursor != 1 {
		t.Errorf("a click on an open page does not move the focus, cursor %d", v.Cursor)
	}
}

func TestRestoreOnAnOpenPageFollowsTheCheckpointKind(t *testing.T) {
	v := opened(sample())
	v.Click(0)

	if act, _ := v.Key("s"); act != Restore {
		t.Errorf("s on a restorable page = %v", act)
	}

	if text := plain(v.Render(style.Palette{}, area(120, 40), -1)); !strings.Contains(text, "s restore") {
		t.Errorf("the page footer offers restore\n%s", text)
	}

	undone := opened(sample())
	undone.Click(2)

	if act, _ := undone.Key("s"); act != None {
		t.Errorf("s on an undone page = %v", act)
	}

	text := plain(undone.Render(style.Palette{}, area(120, 40), -1))

	if strings.Contains(text, "s restore") || !strings.Contains(text, "u undo") {
		t.Errorf("the undone page footer drops restore\n%s", text)
	}
}

func TestQLeavesOneLevelLikeEsc(t *testing.T) {
	v := opened(sample())
	v.Key("\r")

	if act, _ := v.Key("q"); act != None || v.Detailed() {
		t.Errorf("q on a page goes back: %v %v", act, v.Detailed())
	}

	if act, _ := v.Key("q"); act != Close {
		t.Errorf("q on the list closes: %v", act)
	}
}

func TestLeftLeavesThePage(t *testing.T) {
	v := opened(sample())
	v.Key("\r")
	v.Key("\x1b[D")

	if v.Detailed() {
		t.Error("left leaves the page")
	}
}

func TestEnterDrillsIntoTheFilesAndEscGoesBackOneLevel(t *testing.T) {
	v := opened(sample())

	if act, taken := v.Key("\r"); act != None || !taken || !v.Detailed() {
		t.Fatalf("enter: %v %v detailed %v", act, taken, v.Detailed())
	}

	text := plain(v.Render(style.Palette{}, area(120, 40), -1))
	wants := []string{"fix the parser", "parser.go", "modified", "parser_test.go", "created", "1.2 KiB", "esc back"}

	for _, want := range wants {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q\n%s", want, text)
		}
	}

	if act, _ := v.Key("\x1b"); act != None || v.Detailed() {
		t.Errorf("first esc goes back: %v detailed %v", act, v.Detailed())
	}

	if act, _ := v.Key("\x1b"); act != Close {
		t.Errorf("second esc closes: %v", act)
	}
}

func TestKeysChooseAndAct(t *testing.T) {
	v := opened(sample())
	v.Render(style.Palette{}, area(120, 40), -1)

	v.Key("\x1b[B")

	if v.Target() != 1 {
		t.Errorf("down focuses the second checkpoint, got #%d", v.Target())
	}

	for key, want := range map[string]Action{"u": Undo, "r": Redo, "s": Restore} {
		if act, _ := v.Key(key); act != want {
			t.Errorf("%q = %v, want %v", key, act, want)
		}
	}

	v.Key("\x1b[B")

	if act, _ := v.Key("s"); act != None {
		t.Errorf("an undone checkpoint cannot be restored, got %v", act)
	}

	if text := plain(v.Render(style.Palette{}, area(120, 40), -1)); strings.Contains(text, "s restore") {
		t.Errorf("the footer drops restore on an undone row\n%s", text)
	}
}

func TestClickOpensTheFilesOfTheRow(t *testing.T) {
	v := opened(sample())
	v.Click(1)

	if !v.Detailed() || v.Target() != 1 {
		t.Errorf("detailed %v, target %d", v.Detailed(), v.Target())
	}
}
