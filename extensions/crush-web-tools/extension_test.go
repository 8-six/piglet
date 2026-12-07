package crushwebtools

import (
	"slices"
	"testing"
)

func TestActiveToolsHidesAndRestoresOnlyTheWebTools(t *testing.T) {
	var hidden []string

	active := []string{"read", SearchTool, FetchTool}

	off := hideTools(active, &hidden)
	if !slices.Equal(off, []string{"read"}) || len(hidden) != 2 {
		t.Fatalf("off = %v, hidden = %v", off, hidden)
	}

	on := showTools(off, &hidden)
	if !slices.Equal(on, active) || hidden != nil {
		t.Errorf("on = %v, hidden = %v", on, hidden)
	}

	// A tool the user turned off is not one this extension hid, so it stays off.
	if got := showTools([]string{"read"}, &hidden); !slices.Equal(got, []string{"read"}) {
		t.Errorf("restored a tool it did not hide: %v", got)
	}
}

func TestExtensionBuilds(t *testing.T) {
	if Extension() == nil {
		t.Fatal("no extension")
	}
}
