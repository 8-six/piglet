package dialog

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestTabs_ListsTheTabsBesideTheRows(t *testing.T) {
	t.Parallel()

	var modal Modal

	tabs := Tabs{
		Title: "Settings", Names: []string{"General", "Display", "Images"}, Current: 1,
		Rows: []Row{{Title: "Theme", Info: "dark"}, {Title: "Accent"}}, Filter: &Input{}, Side: 7, Most: 90, Tallest: 2,
	}
	block := modal.Tabs(style.Palette{}, "s", tabs, Area{W: 200, Rows: 50})

	if width := ansi.StringWidth(block.Lines[0]); width != 90 {
		t.Errorf("width = %d", width)
	}

	for i, name := range tabs.Names {
		row, span := ansi.Strip(block.Lines[block.TabRows[i]]), block.Tabs[i]
		if !strings.Contains(ansi.Cut(row, span[0], span[1]), name) {
			t.Errorf("a click on %s lands in %q", name, row)
		}
	}

	row := ansi.Strip(block.Lines[block.List.Top])
	if !strings.Contains(row, "General") || !strings.Contains(row, "Theme") {
		t.Errorf("the first row is %q", row)
	}
}

func TestSideList_ScrollsToTheOpenTab(t *testing.T) {
	t.Parallel()

	list := sideList{names: []string{"a", "b", "c", "d"}, current: 3, width: 1}
	rows := []string{"", ""}
	list.beside(style.Palette{}, rows, 5)

	if !strings.Contains(ansi.Strip(rows[1]), "d") {
		t.Errorf("rows = %q", rows)
	}

	if _, spans := list.hits(4); spans[0] != [2]int{} || spans[3] == [2]int{} {
		t.Errorf("spans = %v", spans)
	}
}
