package dialog

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestSelectorBlock(t *testing.T) {
	var modal Modal

	sel := fe.Selector{
		Title:      "Select model",
		Searchable: true,
		Query:      "so",
		Selected:   "b",
		Items: []fe.SelectorItem{
			{ID: "a", Label: "alpha"},
			{ID: "b", Label: "sonnet", Detail: "anthropic", Checked: true},
		},
	}

	block := modal.Selector(style.Palette{}, "selector.1", sel, area(100, 40))
	text := ansi.Strip(strings.Join(block.Lines, "\n"))

	for _, want := range []string{"Select model ╱", "> so", "alpha", "sonnet", "✓ anthropic", "enter select"} {
		if !strings.Contains(text, want) {
			t.Errorf("dialog lacks %q:\n%s", want, text)
		}
	}

	if block.X != (100-MaxWidth)/2 || block.Y != (40-len(block.Lines))/2 {
		t.Errorf("block at %d,%d is not centred", block.X, block.Y)
	}
}

func TestSelectorScrollsToSelection(t *testing.T) {
	var modal Modal

	items := make([]fe.SelectorItem, 40)
	for i := range items {
		items[i] = fe.SelectorItem{ID: string(rune('A' + i)), Label: strings.Repeat("x", i%7+1) + string(rune('A'+i))}
	}

	sel := fe.Selector{Title: "Pick", Items: items, Selected: items[30].ID}
	text := ansi.Strip(strings.Join(modal.Selector(style.Palette{}, "s", sel, area(100, 24)).Lines, "\n"))

	if !strings.Contains(text, string(items[30].Label[len(items[30].Label)-1])) || strings.Contains(text, "A\n") {
		t.Errorf("selected row not shown:\n%s", text)
	}
}

func TestSelectorNotesAreCutToTheFrame(t *testing.T) {
	var modal Modal

	sel := fe.Selector{
		Title: "Pick", Description: strings.Repeat("long ", 40), Items: []fe.SelectorItem{{ID: "a", Label: "a"}},
	}
	block := modal.Selector(style.Palette{}, "s", sel, area(100, 30))

	for _, line := range block.Lines {
		if w := ansi.StringWidth(line); w != MaxWidth {
			t.Errorf("row width %d, want %d: %q", w, MaxWidth, ansi.Strip(line))
		}
	}

	if !strings.Contains(ansi.Strip(strings.Join(block.Lines, "\n")), "…") {
		t.Error("long description is not cut with an ellipsis")
	}
}
