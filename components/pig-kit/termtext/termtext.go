// Package termtext removes terminal control sequences from text that a tool, a model or a file wrote.
package termtext

import (
	"strings"
	"unicode/utf8"
)

// Plain is text without escape sequences and control characters. Line breaks and tabs stay.
func Plain(text string) string {
	if !strings.ContainsFunc(text, isControl) {
		return text
	}

	return clean(text, func(part string) bool { return part == "\n" || part == "\t" })
}

// Styled is one painted row with only the sequences that cannot move the cursor or change the terminal: colours and
// links.
func Styled(row string) string {
	if !unsafe(row) {
		return row
	}

	return clean(row, isStyle)
}

const (
	esc = 0x1b
	bel = 0x07
	del = 0x7f

	firstPrintable = 0x20
	afterC1        = 0xa0
)

// unsafe reports whether row holds a control other than a colour, without allocating: it runs for every painted row.
func unsafe(row string) bool {
	for i := 0; i < len(row); {
		r, size := utf8.DecodeRuneInString(row[i:])

		if r == esc {
			n := sequence(row[i:])
			if !isStyle(row[i : i+n]) {
				return true
			}

			i += n

			continue
		}

		if isControl(r) {
			return true
		}

		i += size
	}

	return false
}

// clean drops every control and escape sequence of text but the ones keep accepts.
func clean(text string, keep func(part string) bool) string {
	var out strings.Builder

	for i := 0; i < len(text); {
		r, size := utf8.DecodeRuneInString(text[i:])

		if r == esc {
			size = sequence(text[i:])
		}

		if part := text[i : i+size]; !isControl(r) || keep(part) {
			_, _ = out.WriteString(part) // writes to a [strings.Builder] cannot fail
		}

		i += size
	}

	return out.String()
}

func isControl(r rune) bool { return r < firstPrintable || r >= del && r < afterC1 }

// isStyle reports a colour (SGR) sequence or an OSC 8 link.
func isStyle(sequence string) bool {
	if strings.HasPrefix(sequence, "\x1b]8;") {
		return strings.HasSuffix(sequence, "\x1b\\") || strings.HasSuffix(sequence, "\x07")
	}

	params, found := strings.CutPrefix(sequence, "\x1b[")
	params, final := strings.CutSuffix(params, "m")

	return found && final && strings.Trim(params, "0123456789;:") == ""
}

// sequence is the length of the escape sequence text starts with.
func sequence(text string) int {
	if len(text) == 1 {
		return 1
	}

	switch text[1] {
	case '[':
		return span(text, 2, 0x20, 0x3f) //nolint:mnd // the CSI parameter and intermediate bytes
	case ']', 'P', 'X', '^', '_':
		return stringSequence(text)
	default:
		return span(text, 1, 0x20, 0x2f) //nolint:mnd // the intermediate bytes
	}
}

// span is the length of a sequence with bytes from low to high after start and one final byte.
func span(text string, start int, low, high byte) int {
	i := start
	for i < len(text) && text[i] >= low && text[i] <= high {
		i++
	}

	if i < len(text) && text[i] > high && text[i] < del {
		i++
	}

	return i
}

// stringSequence is the length of an OSC, DCS, SOS, PM or APC sequence. One without its end stops at the line break, so
// it cannot hide the lines after it.
func stringSequence(text string) int {
	for i := 2; i < len(text); i++ {
		switch text[i] {
		case bel:
			return i + 1
		case '\n':
			return i
		case esc:
			if strings.HasPrefix(text[i:], "\x1b\\") {
				return i + 2 //nolint:mnd // ESC and the backslash
			}

			return i
		default:
		}
	}

	return len(text)
}
