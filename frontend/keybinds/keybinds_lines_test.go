package keybinds

import (
	"slices"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestLinesTable(t *testing.T) {
	var palette style.Palette

	for _, width := range []int{110, 60} {
		lines := Lines(palette, Bindings, width)
		assertText(t, lines)

		for _, line := range lines {
			if w := ansi.StringWidth(line); w != width {
				t.Fatalf("row width = %d, want %d: %q", w, width, ansi.Strip(line))
			}
		}
	}

	plain := make([]string, 0, len(Bindings))
	for _, line := range Lines(palette, Bindings, 110) {
		plain = append(plain, ansi.Strip(line))
	}

	descColumn := -1

	for _, b := range Bindings {
		row := slices.IndexFunc(plain, func(line string) bool {
			return strings.HasPrefix(line, b.Keys+" ") && strings.Contains(line, "  "+b.Desc)
		})
		if row < 0 {
			t.Errorf("binding %q %q is not a row of the table", b.Keys, b.Desc)

			continue
		}

		gap, _, _ := strings.Cut(plain[row], "  "+b.Desc)
		at := ansi.StringWidth(gap)

		if descColumn >= 0 && at != descColumn {
			t.Errorf("description of %q starts at cell %d, want the common column %d", b.Keys, at, descColumn)
		}

		descColumn = at
	}
}

func TestLinesGroupsKeepFirstAppearanceOrder(t *testing.T) {
	table := []Binding{
		{Category: "B", Keys: "b1", Desc: "one"},
		{Category: "A", Keys: "a1", Desc: "two"},
		{Category: "B", Keys: "b2", Desc: "three"},
	}

	got := ansi.Strip(strings.Join(Lines(style.Palette{}, table, 30), "\n"))

	if strings.Index(got, "B ") > strings.Index(got, "A ") || strings.Index(got, "b2") > strings.Index(got, "A ") {
		t.Errorf("categories are not grouped in order of first appearance:\n%s", got)
	}

	if strings.Count(got, "B ") != 1 {
		t.Errorf("category B has its header drawn more than once:\n%s", got)
	}
}

func assertText(t *testing.T, lines []string) {
	t.Helper()

	joined := ansi.Strip(strings.Join(lines, "\n"))

	for _, want := range []string{
		"Overlays", "Editing", "Chat", "Dialogs", "Mouse", "Session", "ctrl+j", "ctrl+p",
		"commands", "keybinds",
	} {
		if !strings.Contains(joined, want) {
			t.Errorf("missing %q", want)
		}
	}
}
