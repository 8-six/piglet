package editor

import "unicode"

// class is what a rune counts as when the cursor jumps by a word.
type class int

const (
	space class = iota
	word
	punct
)

func classOf(r rune) class {
	switch {
	case unicode.IsSpace(r):
		return space
	case unicode.IsLetter(r), unicode.IsDigit(r), r == '_':
		return word
	default:
		return punct
	}
}

// WordStart is the offset (in runes) where the word before offset begins: spaces are skipped, then the run of letters
// and digits or of punctuation.
func WordStart(text []rune, offset int) int {
	i := min(max(offset, 0), len(text))

	for i > 0 && classOf(text[i-1]) == space {
		i--
	}

	if i == 0 {
		return 0
	}

	kind := classOf(text[i-1])
	for i > 0 && classOf(text[i-1]) == kind {
		i--
	}

	return i
}

// WordEnd is the offset (in runes) where the word after offset ends.
func WordEnd(text []rune, offset int) int {
	i := min(max(offset, 0), len(text))

	for i < len(text) && classOf(text[i]) == space {
		i++
	}

	if i == len(text) {
		return i
	}

	kind := classOf(text[i])
	for i < len(text) && classOf(text[i]) == kind {
		i++
	}

	return i
}
