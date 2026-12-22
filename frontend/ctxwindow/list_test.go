package ctxwindow

import (
	"strings"
	"testing"

	"github.com/8-six/truffle/frontend/prune"
	"github.com/8-six/truffle/frontend/style"
)

func TestView_PruningIsTheLastItem(t *testing.T) {
	v := opened(t)
	v.Prune = &prune.Data{Enabled: true}
	v.ShowPruning()
	render(v)

	items := v.items()
	if !items[len(items)-1].pruning || !v.pruningOpen {
		t.Fatalf("items = %d", len(items))
	}

	v.Cursor = len(items) - 1
	v.activate()

	if v.pruningOpen {
		t.Error("the section did not close")
	}
}

func TestView_EmptyDataSaysSo(t *testing.T) {
	v := &View{}
	layout := v.listLines(style.Palette{}, 60, -1)

	if !strings.Contains(strings.Join(layout.lines, "\n"), "No context data yet") || v.hits(layout) != nil {
		t.Errorf("lines = %q", layout.lines)
	}
}

func TestView_GridFollowsTheSetting(t *testing.T) {
	v := opened(t)

	for grid, want := range map[string]int{"blocks": 3, "compact": 1} {
		v.Grid = grid
		if _, rows := v.gridShape(40); rows != want {
			t.Errorf("%s = %d rows", grid, rows)
		}
	}

	if v.gridLines(style.Palette{}, minGrid-1) != nil {
		t.Error("a narrow grid is drawn")
	}
}
