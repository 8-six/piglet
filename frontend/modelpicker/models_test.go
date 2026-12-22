package modelpicker

import (
	"slices"
	"testing"
)

const (
	specA = "p/a"
	specB = "p/b"
)

func list() List {
	return List{
		Current: specA, Default: specB, Thinking: "high", Levels: []string{"low", "high", "xhigh"},
		Available: []Model{
			{Provider: "p", ID: "a", Name: "Alpha", ContextWindow: 200000},
			{Provider: "p", ID: "b"},
		},
		Pinned: []string{specB},
	}
}

func TestList_EntriesPutPinnedFirstAndFilter(t *testing.T) {
	got := list().Entries("")
	if len(got) != 2 || got[0].Value != specB || got[0].Tag != PinnedTag || !got[0].Default || !got[1].Current {
		t.Errorf("entries = %+v", got)
	}

	got = list().Entries("alph")
	if len(got) != 1 || got[0].Title != "Alpha" || got[0].Info != "a 200k" {
		t.Errorf("filtered = %+v", got)
	}

	if len(list().Entries("zzz")) != 0 {
		t.Error("an unmatched query kept models")
	}
}

func TestList_NeighbourWrapsAround(t *testing.T) {
	for _, step := range []int{1, -1} {
		got, ok := list().Neighbour(step)
		if !ok || got.Value != specB {
			t.Errorf("step %d = %+v, %v", step, got, ok)
		}
	}

	if _, ok := (List{}).Neighbour(1); ok {
		t.Error("an empty list has a neighbour")
	}
}

func TestList_LevelEntriesMarkTheCurrentOne(t *testing.T) {
	got := list().LevelEntries(" HIGH")
	if len(got) != 2 || !got[0].Current || got[1].Title != "X-High" {
		t.Errorf("levels = %+v", got)
	}

	if Capitalise("") != "" || Capitalise("low") != "Low" {
		t.Error("levels are not capitalised")
	}
}

func TestToggle_AddsAndRemovesWithoutChangingTheInput(t *testing.T) {
	pinned := []string{specA}

	if got := Toggle(pinned, specB); !slices.Equal(got, []string{specA, specB}) {
		t.Errorf("add = %v", got)
	}

	if got := Toggle(pinned, specA); len(got) != 0 || pinned[0] != specA {
		t.Errorf("remove = %v, input %v", got, pinned)
	}
}
