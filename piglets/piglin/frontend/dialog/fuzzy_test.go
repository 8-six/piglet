package dialog

import (
	"slices"
	"testing"
)

func TestFuzzy_RanksWordStartsAndRuns(t *testing.T) {
	_, match, ok := Fuzzy("open model", "om")
	if !ok || !slices.Equal(match, []int{0, 5}) {
		t.Errorf("match = %v, %v", match, ok)
	}

	run, _, _ := Fuzzy("model", "mod")
	spread, _, _ := Fuzzy("m o d", "mod")

	if run <= spread {
		t.Errorf("run %d, spread %d", run, spread)
	}

	if _, _, ok = Fuzzy("abc", "cab"); ok {
		t.Error("out of order matched")
	}

	if _, match, ok = Fuzzy("abc", " "); !ok || match != nil {
		t.Error("an empty query does not match")
	}

	if Matches("abc", "") != nil || !slices.Equal(Matches("abc", "B"), []int{1}) {
		t.Error("Matches is wrong")
	}
}

func TestRank_PutsWhatWasTypedFirst(t *testing.T) {
	t.Parallel()

	for query, order := range map[string][]string{
		"switch mode": {"Switch Mode", "Switch Model", "Switch To My Other Desk"},
		"theme":       {"Theme", "Theme colors", "Light theme", "Mytheme", "The Mean", "Default thinking level"},
	} {
		for i := 1; i < len(order); i++ {
			if Rank(order[i-1], query) <= Rank(order[i], query) {
				t.Errorf("%q: %q does not come before %q", query, order[i-1], order[i])
			}
		}
	}
}
