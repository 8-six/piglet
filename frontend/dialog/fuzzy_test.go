package dialog

import (
	"slices"
	"testing"
)

func TestFuzzyFindsSubsequencesOnly(t *testing.T) {
	if _, _, ok := Fuzzy("Switch Model", "swm"); !ok {
		t.Error("a subsequence did not match")
	}

	if _, _, ok := Fuzzy("Switch Model", "msw"); ok {
		t.Error("runes out of order matched")
	}

	if _, match, ok := Fuzzy("GPT-5 Mini", "gpt mini"); !ok || len(match) != 7 {
		t.Errorf("spaces in the query: match %v, ok %v", match, ok)
	}
}

func TestFuzzyRanksTighterAndEarlierMatchesHigher(t *testing.T) {
	tests := []struct {
		name          string
		query         string
		better, worse string
	}{
		{name: "prefix beats middle", query: "mod", better: "Model", worse: "Next Model"},
		{name: "adjacent beats scattered", query: "son", better: "Sonnet", worse: "Sessions On"},
		{name: "word starts beat inner runes", query: "nm", better: "Next Model", worse: "Unmapped"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			b, _, _ := Fuzzy(tt.better, tt.query)
			w, _, _ := Fuzzy(tt.worse, tt.query)

			if b <= w {
				t.Errorf("%q scored %d, %q scored %d", tt.better, b, tt.worse, w)
			}
		})
	}
}

func TestFuzzyHighlightsTheBestRun(t *testing.T) {
	_, match, _ := Fuzzy("a-x ab", "ab")
	if !slices.Equal(match, []int{4, 5}) {
		t.Errorf("match = %v, want the adjacent pair at 4 and 5", match)
	}
}
