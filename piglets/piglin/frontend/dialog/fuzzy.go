package dialog

import (
	"math"
	"strings"
	"unicode"
)

// Fuzzy scores a case-insensitive subsequence match: adjacent runes and word starts score more, gaps less.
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

	return best + closeness(strings.ToLower(text), strings.ToLower(strings.TrimSpace(query))), match, true
}

// Rank is the score of [Fuzzy], or less than any score when text does not match.
func Rank(text, query string) int {
	score, _, ok := Fuzzy(text, query)
	if !ok {
		return math.MinInt
	}

	return score
}

// Points of closeness, far above what a scattered match of one line can score.
const (
	closeWithin = 1000 * (iota + 1)
	closeWord
	closePrefix
	closeEqual
)

// closeness ranks text that holds query as it was typed: the same text, then a prefix, a word start and any place.
func closeness(text, query string) int {
	switch at := strings.Index(text, query); {
	case at < 0:
		return 0
	case text == query:
		return closeEqual
	case at == 0:
		return closePrefix
	case strings.Contains(text, " "+query):
		return closeWord
	default:
		return closeWithin
	}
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
