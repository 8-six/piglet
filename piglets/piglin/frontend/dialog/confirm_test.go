package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func screen(b Block) string { return ansi.Strip(strings.Join(b.Lines, "\n")) }

func TestModal_ChooseAndConfirmDraw(t *testing.T) {
	var m Modal

	area := Area{W: 60, Rows: 20}
	choice := m.Choose(style.Palette{}, "c", Choice{Title: "Pick", Rows: []Row{{Title: "one"}, {Title: "two"}}}, area)

	if !strings.Contains(screen(choice), "two") || choice.List == nil || len(choice.List.Rows) != 2 {
		t.Errorf("choice:\n%s", screen(choice))
	}

	confirm := m.Confirm(style.Palette{}, "d", Confirm{Title: "Delete it?", Text: "gone", Yes: "Delete"}, area)

	got := screen(confirm)
	for _, want := range []string{"Delete it?", "gone", "[ Cancel ]  [ Delete ]", "y delete", "esc cancel"} {
		if !strings.Contains(got, want) {
			t.Errorf("the dialog lacks %q:\n%s", want, got)
		}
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

func TestButton_TellsTheFocusAndTheDangerWithoutColours(t *testing.T) {
	t.Parallel()

	p := style.Palette{
		style.Surface: "#010101", style.Accent: "#020202", style.OnAccent: "#030303", style.Danger: "#040404",
		style.Base: "#050505", style.Text: "#060606",
	}

	for name, tt := range map[string][2]string{
		"focused":       {Button(p, "Go", false, true), style.Strong(p.Fill(style.Accent, style.OnAccent, "  Go  "))},
		"danger":        {Button(p, "Go", true, true), style.Strong(p.Fill(style.Danger, style.Base, "  Go  "))},
		"at rest":       {Button(p, "Go", false, false), p.Bg(style.Surface, p.Fg(style.Text, "  Go  "))},
		"plain":         {Button(style.Palette{}, "Go", false, false), "[ Go ]"},
		"plain focused": {Button(style.Palette{}, "Go", false, true), style.Reverse("[ Go ]")},
	} {
		if tt[0] != tt[1] {
			t.Errorf("%s = %q, want %q", name, tt[0], tt[1])
		}
	}
}
