package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/style"
)

func TestBind_TabsDependOnShift(t *testing.T) {
	for k, want := range map[keys.Key]Command{
		{Name: keys.Tab}: CmdNextTab, {Name: keys.Tab, Shift: true}: CmdPrevTab, {Name: keys.Up}: CmdUp,
		{Name: keys.Up, Release: true}: CmdNone, {Name: keys.Insert}: CmdNone,
	} {
		if got := Bind(k); got != want {
			t.Errorf("Bind(%+v) = %d", k, got)
		}
	}

	if ReadingCommand("j") != CmdDown || ReadingCommand("x") != CmdNone {
		t.Error("reading keys are wrong")
	}
}

func TestStep_WrapsSinglesAndClampsPages(t *testing.T) {
	for _, tt := range []struct {
		at   int
		cmd  Command
		want int
	}{
		{0, CmdUp, 19},
		{19, CmdDown, 0},
		{-1, CmdUp, 19},
		{15, CmdPageDown, 19},
		{3, CmdPageUp, 0},
		{3, CmdTop, 0},
		{3, CmdBottom, 19},
		{99, CmdNone, 19},
		{-1, CmdNone, 0},
	} {
		if got := Step(20, tt.at, tt.cmd); got != tt.want {
			t.Errorf("Step(%d, %d) = %d, want %d", tt.at, tt.cmd, got, tt.want)
		}
	}

	if Step(0, 0, CmdDown) != -1 {
		t.Error("an empty list has a row")
	}
}

func TestStepOver_SkipsHeaders(t *testing.T) {
	header := func(i int) bool { return i == 0 || i == 2 }

	for _, tt := range []struct {
		at   int
		cmd  Command
		want int
	}{{1, CmdDown, 3}, {3, CmdUp, 1}, {1, CmdUp, 3}, {3, CmdTop, 1}} {
		if got := StepOver(4, tt.at, tt.cmd, header); got != tt.want {
			t.Errorf("StepOver(%d, %d) = %d, want %d", tt.at, tt.cmd, got, tt.want)
		}
	}

	if StepOver(2, 0, CmdDown, func(int) bool { return true }) != -1 || StepOver(0, 0, CmdDown, header) != -1 {
		t.Error("a list of headers has a row")
	}
}

func TestHelpLineAndInput_FitTheWidth(t *testing.T) {
	got := ansi.Strip(HelpLine(style.Palette{}, []Hint{HintChoose, HintClose}, 40))
	if !strings.Contains(got, "choose") || !strings.Contains(got, "esc close") {
		t.Errorf("help = %q", got)
	}

	view := Input{Text: "abcdef", Cursor: 6, Anchor: 6}.view(style.Palette{}, 4)
	if ansi.Strip(view) != "def " {
		t.Errorf("view = %q", ansi.Strip(view))
	}

	selected := Input{Text: "abc", Cursor: 3, Anchor: 1}.view(style.Palette{}, 10)
	if !strings.Contains(selected, "\x1b[7mb") {
		t.Errorf("selection = %q", selected)
	}
}

func TestHelpRows_TakeASecondRowWhenNarrow(t *testing.T) {
	list := []Hint{HintChoose, {"c", "copy"}, HintClose}

	if got := HelpRows(style.Palette{}, list, 60); len(got) != 1 {
		t.Errorf("wide = %q", got)
	}

	got := HelpRows(style.Palette{}, list, 24)
	if len(got) != 2 || ansi.Strip(got[1]) != "  esc close" || !strings.Contains(ansi.Strip(got[0]), "copy") {
		t.Errorf("narrow = %q", got)
	}
}
