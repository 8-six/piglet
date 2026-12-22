// Package glob is a Go port of the matching rules of micromatch/picomatch (JavaScript): `*`, `**`, `?`, character
// classes, nested `{a,b}` braces and `{1..3}` ranges, and the extglobs `@(a|b)`, `!(a)`, `+(a)`, `*(a)` and `?(a)`.
package glob

// Pattern is a compiled glob.
type Pattern struct {
	source string
	// nodes are the compiled pattern, without a leading !.
	nodes []node
	// negated is a leading !: the pattern matches what nodes do not.
	negated bool
	opts    Options
}

// Compile parses a pattern. Every pattern compiles: malformed groups are literal text, as in micromatch.
func Compile(pattern string, opts Options) *Pattern {
	src := []rune(pattern)
	negated := false

	for len(src) > 0 && src[0] == '!' && (len(src) == 1 || src[1] != '(') {
		negated = !negated
		src = src[1:]
	}

	p := &parser{src: src, opts: opts}

	return &Pattern{source: pattern, nodes: p.sequence(stopSet{}), negated: negated, opts: opts}
}

// Match reports whether the whole input matches.
func (p *Pattern) Match(input string) bool {
	m := &matcher{in: []rune(input), opts: p.opts}
	end := m.sequence(p.nodes, m.single(0))

	return end[len(m.in)] != p.negated
}

// Match compiles pattern and matches input in one call.
func Match(pattern, input string, opts Options) bool { return Compile(pattern, opts).Match(input) }

// MatchAny reports whether any of the patterns matches input (micromatch.isMatch with a list).
func MatchAny(patterns []string, input string, opts Options) bool {
	for _, pattern := range patterns {
		if Match(pattern, input, opts) {
			return true
		}
	}

	return false
}
