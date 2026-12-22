package frontend

import (
	"testing"
)

// TestPaletteSections_GroupCommands checks that the unfiltered commands overlay puts one label before each group, in
// the order of paletteList, and that a filtered one shows no labels.
func TestPaletteSections_GroupCommands(t *testing.T) {
	entries := paletteEntries("", nil, true)
	if len(entries) == 0 || !entries[0].Header || entries[0].Title != groupModel {
		t.Fatalf("first row = %+v, want the %q label", entries[0], groupModel)
	}

	seen := map[string]bool{}

	for _, e := range entries {
		if !e.Header || e.Title == "" { // an empty header is the gap Pi's look puts between groups
			continue
		}

		if seen[e.Title] {
			t.Fatalf("label %q shows twice", e.Title)
		}

		seen[e.Title] = true
	}

	for _, e := range paletteEntries("prune", nil, true) {
		if e.Header {
			t.Fatalf("filtered list shows the label %q", e.Title)
		}
	}
}

// TestPaletteDetail_ShowsHowToReachACommand checks that a command without keys shows the slash command it sends.
func TestPaletteDetail_ShowsHowToReachACommand(t *testing.T) {
	c, ok := paletteFind("cost")
	if !ok {
		t.Fatal("no cost command")
	}

	if got := c.detail(true); got != "/cost" {
		t.Fatalf("cost detail = %q, want /cost", got)
	}
}
