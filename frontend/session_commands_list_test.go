package frontend

import (
	"slices"
	"testing"

	"github.com/8-six/pig-crush/frontend/keybinds"
)

func TestEntriesFilterByTitleWords(t *testing.T) {
	tests := []struct {
		query string
		want  []string
	}{
		{"", []string{"Switch Model", "Reasoning Effort", "Next Model"}},
		{"model", []string{"Switch Model", "Next Model", "Previous Model"}},
		{"NEXT mod", []string{"Next Model"}},
		{"zzz", nil},
	}

	for _, tt := range tests {
		var titles []string
		for _, e := range paletteEntries(tt.query, nil) {
			titles = append(titles, e.Title)
		}

		for _, want := range tt.want {
			if !slices.Contains(titles, want) {
				t.Errorf("query %q lacks %q in %v", tt.query, want, titles)
			}
		}

		if tt.want == nil && len(titles) != 0 {
			t.Errorf("query %q found %v", tt.query, titles)
		}
	}
}

func TestEntriesShowTheirBindingKeys(t *testing.T) {
	for _, e := range paletteEntries("context", nil) {
		if e.Detail != keybinds.KeysOf(keybinds.BindContext) || e.Detail == "" {
			t.Errorf("context row shows %q", e.Detail)
		}
	}
}

func TestIDsAndTitlesAreUnique(t *testing.T) {
	ids, titles := map[string]bool{}, map[string]bool{}

	for _, c := range paletteList() {
		if ids[c.ID] || titles[c.Title] {
			t.Errorf("duplicate command %+v", c)
		}

		ids[c.ID], titles[c.Title] = true, true
	}
}

func TestFind(t *testing.T) {
	if c, ok := paletteFind("undo"); !ok || c.Send != "/undo" {
		t.Errorf("Find(undo) = %+v, %v", c, ok)
	}

	if _, ok := paletteFind("nope"); ok {
		t.Error("Find(nope) found a command")
	}
}

func TestEntriesLeaveOutCommandsOfMissingExtensions(t *testing.T) {
	titles := func(registered []string) []string {
		entries := paletteEntries("", registered)
		got := make([]string, 0, len(entries))

		for _, e := range entries {
			got = append(got, e.Title)
		}

		return got
	}

	without := titles([]string{"sessions", "todos", "tools", "cost", "prompts", "agent"})
	for _, gone := range []string{"Prune Now", "Undo", "Redo"} {
		if slices.Contains(without, gone) {
			t.Errorf("%q shows without its extension: %v", gone, without)
		}
	}

	for _, kept := range []string{"Switch Model", "Context", "Sessions", "Switch Mode"} {
		if !slices.Contains(without, kept) {
			t.Errorf("%q is missing: %v", kept, without)
		}
	}

	if all := titles(nil); !slices.Contains(all, "Undo") {
		t.Error("an unknown command list hid Undo")
	}
}

func TestEntriesPutTheBestFuzzyMatchFirst(t *testing.T) {
	got := paletteEntries("kb", nil)
	if len(got) == 0 || got[0].Title != "Keybinds" {
		t.Errorf("first entry for kb = %+v, want Keybinds", got)
	}

	for _, e := range paletteEntries("ctx", nil) {
		if e.Title == "Context" {
			return
		}
	}

	t.Error("a scattered subsequence (ctx in Context) found nothing")
}
