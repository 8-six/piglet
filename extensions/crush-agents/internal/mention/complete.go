package mention

import (
	"slices"
	"strings"
	"unicode/utf16"
)

// Candidate is one completion for `@`.
type Candidate struct {
	// Value is the text inserted, with its @.
	Value       string
	Description string
}

// Prefix returns the `@word` that ends at the cursor (a UTF-16 column, as PiG counts) and its start column; ok is false
// when the cursor is not on a mention.
func Prefix(line string, col int) (prefix string, start int, ok bool) {
	units := utf16.Encode([]rune(line))
	if col > len(units) {
		col = len(units)
	}

	i := col

	for i > 0 && isNameUnit(units[i-1]) {
		i--
	}

	if i == 0 || units[i-1] != '@' {
		return "", 0, false
	}

	at := i - 1
	if at > 0 && !isBoundary(units[at-1]) {
		return "", 0, false
	}

	return string(utf16.Decode(units[at:col])), at, true
}

// Filter returns the candidates whose value starts with prefix (both with `@`), case-insensitively.
func Filter(candidates []Candidate, prefix string) []Candidate {
	var out []Candidate

	for _, c := range candidates {
		if strings.HasPrefix(strings.ToLower(c.Value), strings.ToLower(prefix)) {
			out = append(out, c)
		}
	}

	return out
}

// isNameUnit reports whether the UTF-16 unit u can be part of a mention name.
func isNameUnit(u uint16) bool {
	return u == '-' || u == '_' || u == '.' || (u >= '0' && u <= '9') || (u >= 'a' && u <= 'z') || (u >= 'A' && u <= 'Z')
}

// isBoundary reports whether u can come right before an @ that starts a mention.
func isBoundary(u uint16) bool {
	return u == ' ' || u == '\t' || u == '(' || u == '[' || u == '{' || u == ','
}

// Apply replaces the `@word` before the cursor with value and a space.
func Apply(lines []string, line, col int, value, prefix string) Completion {
	out := append([]string{}, lines...)

	units := utf16.Encode([]rune(out[line]))
	col = min(col, len(units))

	start := max(col-len(utf16.Encode([]rune(prefix))), 0)
	inserted := utf16.Encode([]rune(value + " "))

	merged := slices.Concat(units[:start], inserted, units[col:])
	out[line] = string(utf16.Decode(merged))

	return Completion{Lines: out, CursorLine: line, CursorCol: start + len(inserted)}
}

// Completion has the fields of sdk.AutocompleteCompletion, which callers convert it to.
type Completion struct {
	// Lines are the editor's lines after the completion.
	Lines []string
	// CursorLine is the cursor's line after it.
	CursorLine int
	// CursorCol is the cursor's column after it.
	CursorCol int
}
