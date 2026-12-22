package dialog

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/style"
)

func TestModal_SelectorNumbersAShortList(t *testing.T) {
	var m Modal

	sel := fe.Selector{Title: "Pick", Selected: "b", Items: []fe.SelectorItem{
		{ID: "a", Label: "alpha"}, {ID: "b", Label: "beta", Checked: true},
	}}
	got := m.Selector(style.Palette{}, "s", sel, Area{W: 60, Rows: 20})
	text := screen(got)

	if !strings.Contains(text, "1. alpha") || !strings.Contains(text, "2. beta") || got.List.Selected != 1 {
		t.Errorf("selector:\n%s", text)
	}

	sel.Confirm = "Really?"

	if text = screen(m.Selector(style.Palette{}, "s", sel, Area{W: 60, Rows: 20})); !strings.Contains(text, "Really?") {
		t.Errorf("confirm:\n%s", text)
	}
}

func TestModal_SettingsPromptAndTabsDraw(t *testing.T) {
	var m Modal

	area := Area{W: 60, Rows: 24}
	set := fe.Settings{Searchable: true, Items: []fe.Setting{{ID: "x", Label: "Theme", Value: "dark"}}}

	for name, block := range map[string]Block{
		"dark":  m.Settings(style.Palette{}, "set", set, area),
		"typed": m.Prompt(style.Palette{}, "p", Prompt{Title: "Name", Input: Input{Text: "typed", Cursor: 5}}, area),
		"row1": m.Tabs(style.Palette{}, "t", Tabs{
			Title: "T", Names: []string{"one", "two"}, Rows: []Row{{Title: "row1"}}, Note: "note",
		}, area),
	} {
		if !strings.Contains(screen(block), name) {
			t.Errorf("no %q in:\n%s", name, screen(block))
		}
	}
}
