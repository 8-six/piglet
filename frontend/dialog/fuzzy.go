package dialog

import (
	"math"
	"strings"
	"unicode"
)

// Fuzzy scores how well query matches text as a case-insensitive subsequence, the way list filters rank their rows:
// runes that follow each other, runes that start a word and a match at the very start score higher, and every rune
// skipped between two matches costs a point. Spaces in query are ignored, so "gpt mini" finds "GPT-5 Mini". match holds
// the rune indexes of text that matched, for highlighting; ok is false when query is not a subsequence of text.
//
// Every start of the first rune is tried and the best run kept, so "ab" in "a-x ab" highlights the later, closer pair.
func Fuzzy(text, query string) (score int, match []int, ok bool) {
	want := []rune(strings.ToLower(strings.ReplaceAll(query, " ", "")))
	if len(want) == 0 {
		return 0, nil, true
	}

	runes := []rune(strings.ToLower(text))
	best := math.MinInt

	for start, r := range runes {
		if r != want[0] {
			continue
		}

		s, found := fuzzyFrom(runes, want, start)
		if found != nil && s > best {
			best, match = s, found
		}
	}

	if match == nil {
		return 0, nil, false
	}

	return best, match, true
}

// Scores of [Fuzzy], in points per rune.
const (
	fuzzyMatch     = 1
	fuzzyAdjacent  = 4 // the rune right after the previous match
	fuzzyWordStart = 3 // the first rune of a word
	fuzzyPrefix    = 5 // the first rune of text
)

// fuzzyFrom matches want greedily from runes[start], which holds want's first rune, and scores the run.
func fuzzyFrom(runes, want []rune, start int) (int, []int) {
	found := make([]int, 0, len(want))
	score := 0

	for i := start; i < len(runes) && len(found) < len(want); i++ {
		if runes[i] != want[len(found)] {
			continue
		}

		score += fuzzyMatch

		switch {
		case i == 0:
			score += fuzzyPrefix + fuzzyWordStart
		case !unicode.IsLetter(runes[i-1]) && !unicode.IsDigit(runes[i-1]):
			score += fuzzyWordStart
		default:
		}

		if n := len(found); n > 0 {
			if gap := i - found[n-1] - 1; gap == 0 {
				score += fuzzyAdjacent
			} else {
				score -= gap
			}
		}

		found = append(found, i)
	}

	if len(found) < len(want) {
		return 0, nil
	}

	return score, found
}
