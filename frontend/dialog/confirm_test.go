package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

func screen(b Block) string { return ansi.Strip(strings.Join(b.Lines, "\n")) }

func TestModal_ChooseAndConfirmDraw(t *testing.T) {
	var m Modal

	area := Area{W: 60, Rows: 20}
	choice := m.Choose(style.Palette{}, "c", Choice{Title: "Pick", Rows: []Row{{Title: "one"}, {Title: "two"}}}, area)

	if !strings.Contains(screen(choice), "two") || choice.List == nil || len(choice.List.Rows) != 2 {
		t.Errorf("choice:\n%s", screen(choice))
	}

	confirm := m.Confirm(style.Palette{}, "d", Confirm{Title: "Sure", Text: "gone", Hints: []Hint{{"y", "yes"}}}, area)
	if got := screen(confirm); !strings.Contains(got, "Sure") || !strings.Contains(got, "gone") {
		t.Errorf("confirm:\n%s", got)
	}
}

func TestDepth_BackClosesAtTheTop(t *testing.T) {
	var d Depth

	d.Push()
	d.Push()

	if !d.Deep() || d.Level() != 2 || d.Back() {
		t.Errorf("level = %d", d.Level())
	}

	d.Reset()

	if d.Deep() || !d.Back() {
		t.Error("the top level does not close")
	}
}
