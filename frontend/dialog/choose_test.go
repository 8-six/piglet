package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestChooseDrawsAFilterableLocalList(t *testing.T) {
	var m Modal

	block := m.Choose(style.Palette{}, "model", Choice{
		Title:    "Switch Model",
		Rows:     []Row{{Title: "alpha"}, {Title: "beta"}},
		Selected: 1,
		Filter:   Input{Text: "be", Cursor: 2, Anchor: 2},
		Hints:    []Hint{HintChoose, HintClose},
	}, area(80, 24))

	text := ansi.Strip(strings.Join(block.Lines, "\n"))
	for _, want := range []string{"Switch Model", "alpha", "beta", "be", "esc close"} {
		if !strings.Contains(text, want) {
			t.Errorf("chooser lacks %q:\n%s", want, text)
		}
	}

	if block.List == nil || block.List.Node != "" || len(block.List.Items) != 2 || block.List.Items[1] != "1" ||
		block.List.Selected != 1 {
		t.Errorf("list hit = %+v, want local items numbered by index with the second selected", block.List)
	}

	if m.Query == nil || m.Query.Text != "be" {
		t.Errorf("the modal keeps no filter row: %+v", m.Query)
	}
}
