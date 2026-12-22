// Package glob is a Go port of the matching rules of micromatch/picomatch (JavaScript): `*`, `**`, `?`, character
// classes, nested `{a,b}` braces and `{1..3}` ranges, and the extglobs `@(a|b)`, `!(a)`, `+(a)`, `*(a)` and `?(a)`.
package glob

import (
	"strconv"
	"strings"
	"unicode"
)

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

// matcher evaluates nodes over sets of input positions: positions[i] is true when the input prefix of length i has been
// matched so far.
type matcher struct {
	in   []rune
	opts Options
}

// positions is a set of input positions, indexed 0 to len(in).
type positions []bool

// empty is a set with no positions.
func (m *matcher) empty() positions { return make(positions, len(m.in)+1) }

// single is the set holding only i.
func (m *matcher) single(i int) positions {
	s := m.empty()
	s[i] = true

	return s
}

func (s positions) any() bool {
	for _, v := range s {
		if v {
			return true
		}
	}

	return false
}

func (s positions) union(o positions) {
	for i, v := range o {
		if v {
			s[i] = true
		}
	}
}

func (m *matcher) segmentStart(i int) bool { return i == 0 || m.in[i-1] == '/' }

// hiddenAt reports whether a wildcard may not consume the rune at i because it is a leading dot.
func (m *matcher) hiddenAt(i int) bool {
	return !m.opts.Dot && i < len(m.in) && m.in[i] == '.' && m.segmentStart(i)
}

// sequence is the positions reached by matching nodes in order from the positions in from.
func (m *matcher) sequence(nodes []node, from positions) positions {
	cur := from

	for _, n := range nodes {
		if !cur.any() {
			return cur
		}

		cur = m.step(n, cur)
	}

	return cur
}

// alternatives is the union of the positions each sequence reaches from from.
func (m *matcher) alternatives(seqs [][]node, from positions) positions {
	out := m.empty()

	for _, seq := range seqs {
		out.union(m.sequence(seq, from))
	}

	return out
}

// equal compares two runes, ignoring case with Options.NoCase.
func (m *matcher) equal(a, b rune) bool {
	if a == b {
		return true
	}

	return m.opts.NoCase && unicode.ToLower(a) == unicode.ToLower(b)
}

// step is the positions reached by matching n once from each position in from.
func (m *matcher) step(n node, from positions) positions {
	switch n := n.(type) {
	case literal:
		return m.stepRune(from, func(_ int, r rune) bool { return m.equal(r, n.r) })
	case anyRune:
		return m.stepRune(from, func(i int, r rune) bool { return r != '/' && !m.hiddenAt(i) })
	case class:
		return m.stepRune(from, func(_ int, r rune) bool { return r != '/' && n.matches(m, r) })
	case star:
		return m.stepStar(from)
	case globstar:
		return m.stepGlobstar(n, from)
	case alternation:
		return m.alternatives(n.seqs, from)
	case repeat:
		return m.stepRepeat(n, from)
	case negation:
		return m.stepNegation(n, from)
	default:
		return m.empty()
	}
}

// stepRune consumes the rune at each position in from that accept allows.
func (m *matcher) stepRune(from positions, accept func(i int, r rune) bool) positions {
	out := m.empty()

	for i, ok := range from {
		if ok && i < len(m.in) && accept(i, m.in[i]) {
			out[i+1] = true
		}
	}

	return out
}

func (m *matcher) stepStar(from positions) positions {
	out := m.empty()

	for i, ok := range from {
		if !ok {
			continue
		}

		out[i] = true
		if m.hiddenAt(i) {
			continue
		}

		for j := i; j < len(m.in); j++ {
			if m.in[j] == '/' && !m.opts.Bash {
				break
			}

			out[j+1] = true
		}
	}

	return out
}

func (m *matcher) stepGlobstar(n globstar, from positions) positions {
	out := m.empty()

	for i, ok := range from {
		if !ok {
			continue
		}

		out[i] = true

		for j := i; j < len(m.in); j++ {
			if m.hiddenAt(j) {
				break
			}

			if !n.trailingSlash || m.in[j] == '/' {
				out[j+1] = true
			}
		}
	}

	return out
}

func (m *matcher) stepRepeat(n repeat, from positions) positions {
	out := m.empty()
	count, frontier := 0, from

	if n.min == 0 {
		out.union(from)
	}

	for frontier.any() && (n.max < 0 || count < n.max) {
		next := m.alternatives(n.seqs, frontier)
		count++

		fresh := m.fresh(next, out)

		if count >= n.min {
			out.union(next)
		}

		if !fresh.any() && count >= n.min {
			break
		}

		frontier = fresh

		if count > len(m.in)+1 {
			break
		}
	}

	return out
}

func (m *matcher) fresh(next, out positions) positions {
	fresh := m.empty()

	for i, v := range next {
		if v && !out[i] {
			fresh[i] = true
		}
	}

	return fresh
}

func (m *matcher) stepNegation(n negation, from positions) positions {
	out := m.empty()

	for i, ok := range from {
		if !ok {
			continue
		}

		excluded := m.alternatives(n.seqs, m.single(i))

		for j := i; j <= len(m.in); j++ {
			if j > i && m.in[j-1] == '/' && !m.opts.Bash {
				break
			}

			if !excluded[j] {
				out[j] = true
			}
		}
	}

	return out
}

func (c class) matches(m *matcher, r rune) bool {
	for _, rg := range c.ranges {
		if rg.has(r) || (m.opts.NoCase && rg.foldHas(r)) {
			return !c.negated
		}
	}

	return c.negated
}

// has reports whether r is in the range.
func (rg runeRange) has(r rune) bool { return r >= rg.lo && r <= rg.hi }

// foldHas reports whether r is in the range with case ignored.
func (rg runeRange) foldHas(r rune) bool {
	lower := unicode.ToLower(r)

	return lower >= unicode.ToLower(rg.lo) && lower <= unicode.ToLower(rg.hi)
}

type node interface {
	// isNode marks the node types; it does nothing.
	isNode()
}

type (
	literal struct {
		r rune
	}
	// anyRune is `?`: one rune other than `/`.
	anyRune struct{}
	// star is `*`: any run of runes, within one segment unless Options.Bash.
	star struct{}
	// globstar is a `**` path segment.
	globstar struct {
		// trailingSlash means it was written `**/`.
		trailingSlash bool
	}
	// class is `[...]`.
	class struct {
		// negated is `[!...]` or `[^...]`.
		negated bool
		// ranges are the runes the class lists; a single rune is a range of one.
		ranges []runeRange
	}
	// alternation is `{a,b}` or `@(a|b)`: exactly one of the sequences.
	alternation struct {
		seqs [][]node
	}
	// repeat is `*(...)`, `+(...)` or `?(...)`.
	repeat struct {
		// min and max bound the repetitions; max < 0 is unbounded.
		min, max int
		seqs     [][]node
	}
	// negation is `!(...)`: any run of runes the sequences do not match.
	negation struct {
		seqs [][]node
	}
)

// runeRange is an inclusive range of runes in a class.
type runeRange struct {
	lo, hi rune
}

func (literal) isNode() {}

func (anyRune) isNode() {}

func (star) isNode() {}

func (globstar) isNode() {}

func (class) isNode() {}

func (alternation) isNode() {}

func (repeat) isNode() {}

func (negation) isNode() {}

// Options mirror the picomatch options that change matching.
type Options struct {
	// Bash makes `*` match `/` too, as picomatch's `bash: true` does. Shell command patterns use it.
	Bash bool
	// Dot lets `*`, `?` and `**` match a leading `.` of a path segment.
	Dot bool
	// NoCase compares letters without case.
	NoCase bool
}

// Command is the option set used for shell command patterns: stars cross `/`, dots are ordinary.
var Command = Options{Bash: true, Dot: true} //nolint:gochecknoglobals // fixed set

// Path is the option set used for file path patterns: picomatch defaults.
var Path = Options{} //nolint:gochecknoglobals // Existing callers use this configurable option set.

type parser struct {
	src []rune
	// pos is the index of the next rune to read.
	pos  int
	opts Options
}

// stop sets end a sequence: the closers and separators of the enclosing group.
type stopSet struct {
	// close ends the group; sep starts its next alternative. Zero for none.
	close, sep rune
}

// peek is the rune offset runes from pos, and false past either end.
func (p *parser) peek(offset int) (rune, bool) {
	i := p.pos + offset
	if i < 0 || i >= len(p.src) {
		return 0, false
	}

	return p.src[i], true
}

// sequence parses until the stop set's closer or separator (not consumed) or the end.
func (p *parser) sequence(stop stopSet) []node {
	var out []node

	for p.pos < len(p.src) {
		r := p.src[p.pos]
		if stop.close != 0 && (r == stop.close || r == stop.sep) {
			return out
		}

		out = append(out, p.element()...)
	}

	return out
}

// element parses the element at pos and advances past it.
func (p *parser) element() []node {
	r := p.src[p.pos]
	next, hasNext := p.peek(1)

	if r == '\\' && hasNext {
		p.pos += 2

		return []node{literal{next}}
	}

	if nodes, ok := p.construct(r, hasNext && next == '('); ok {
		return nodes
	}

	// Anything else, and a group that does not close, is literal text.
	p.pos++

	return []node{literal{r}}
}

// construct parses the pattern syntax that starts with r at pos; false when r is plain text or the group is unclosed.
func (p *parser) construct(r rune, opensGroup bool) ([]node, bool) {
	switch {
	case opensGroup && strings.ContainsRune("@!+*?", r):
		n, ok := p.extglob(r)

		return []node{n}, ok

	case r == '*':
		return []node{p.stars()}, true

	case r == '?':
		p.pos++

		return []node{anyRune{}}, true

	case r == '[':
		n, ok := p.class()

		return []node{n}, ok

	case r == '{':
		return p.brace()

	default:
		return nil, false
	}
}

// stars reads a run of `*`. Two or more stars that fill a whole path segment are a globstar.
//
//nolint:ireturn // the parser builds a tree of node implementations
func (p *parser) stars() node {
	start := p.pos

	for p.pos < len(p.src) && p.src[p.pos] == '*' {
		if n, _ := p.peek(1); p.pos > start && n == '(' {
			break // `**(` : the last star opens an extglob
		}

		p.pos++
	}

	count := p.pos - start
	if count < 2 || p.opts.Bash {
		return star{}
	}

	before := start == 0 || p.src[start-1] == '/'

	after, hasAfter := p.peek(0)
	if before && (!hasAfter || after == '/') {
		if hasAfter {
			p.pos++

			return globstar{trailingSlash: true}
		}

		return globstar{}
	}

	return star{}
}

// group parses `(a|b)` or `{a,b}` bodies starting after the opener; ok is false when it is not closed.
func (p *parser) group(stop stopSet) ([][]node, bool) {
	var seqs [][]node
	for {
		seqs = append(seqs, p.sequence(stop))

		if p.pos >= len(p.src) {
			return nil, false
		}

		if p.src[p.pos] == stop.close {
			p.pos++

			return seqs, true
		}

		p.pos++ // separator
	}
}

// extglob parses an extglob group such as @(a|b) at pos; false when it is not one, and it is literal text.
//
//nolint:ireturn // the parser builds a tree of node implementations
func (p *parser) extglob(kind rune) (node, bool) {
	save := p.pos
	p.pos += 2

	seqs, ok := p.group(stopSet{close: ')', sep: '|'})
	if !ok {
		p.pos = save

		return nil, false
	}

	switch kind {
	case '@':
		return alternation{seqs}, true
	case '!':
		return negation{seqs}, true
	case '+':
		return repeat{min: 1, max: -1, seqs: seqs}, true
	case '*':
		return repeat{min: 0, max: -1, seqs: seqs}, true
	default: // '?'
		return repeat{min: 0, max: 1, seqs: seqs}, true
	}
}

// brace parses a {a,b} or {1..3} group at pos; false when it is not one, and it is literal text.
func (p *parser) brace() ([]node, bool) {
	save := p.pos

	if n, ok := p.braceRange(); ok {
		return []node{n}, true
	}

	p.pos++

	seqs, ok := p.group(stopSet{close: '}', sep: ','})
	if !ok {
		p.pos = save

		return nil, false
	}

	if len(seqs) == 1 { // `{a}` has no alternatives: it is literal text, as in Bash.
		out := []node{literal{'{'}}
		out = append(out, seqs[0]...)

		return append(out, literal{'}'}), true
	}

	return []node{alternation{seqs}}, true
}

const (
	// maxRangeParts is `{first..last..step}`.
	maxRangeParts = 3
	// maxRangeValues bounds a `{1..n}` expansion.
	maxRangeValues = 10000
	// latinLimit ends the runes a POSIX class lists: Latin text.
	latinLimit      = 0x250
	classRangeWidth = 3
	// posixOpenWidth is the `[:` and `:]` around a class name.
	posixOpenWidth = 2
)

// braceRange reads `{1..5}`, `{a..e}` or `{1..9..2}`.
//
//nolint:ireturn // the parser builds a tree of node implementations
func (p *parser) braceRange() (node, bool) {
	end := p.braceEnd()
	if end < 0 {
		return nil, false
	}

	parts := strings.Split(string(p.src[p.pos+1:end]), "..")
	if len(parts) < 2 || len(parts) > maxRangeParts {
		return nil, false
	}

	step, ok := rangeStep(parts)
	if !ok {
		return nil, false
	}

	values, ok := rangeValues(parts[0], parts[1], step)
	if !ok {
		return nil, false
	}

	seqs := make([][]node, len(values))

	for i, v := range values {
		for _, r := range v {
			seqs[i] = append(seqs[i], literal{r})
		}
	}

	p.pos = end + 1

	return alternation{seqs}, true
}

func (p *parser) braceEnd() int {
	end := p.pos + 1
	for end < len(p.src) && p.src[end] != '}' && p.src[end] != '{' && p.src[end] != ',' {
		end++
	}

	if end >= len(p.src) || p.src[end] != '}' {
		return -1
	}

	return end
}

func rangeStep(parts []string) (int, bool) {
	step := 1

	if len(parts) == maxRangeParts {
		s, err := strconv.Atoi(parts[2])
		if err != nil || s == 0 {
			return 0, false
		}

		step = max(s, -s)
	}

	return step, true
}

// rangeValues lists the numbers or single letters from first to last, step apart; false when they are neither.
func rangeValues(first, last string, step int) ([]string, bool) {
	a, err := strconv.Atoi(first)
	if err == nil {
		b, errB := strconv.Atoi(last)
		if errB != nil {
			return nil, false
		}

		return walk(a, b, step, strconv.Itoa)
	}

	ra, rb := []rune(first), []rune(last)
	if len(ra) != 1 || len(rb) != 1 {
		return nil, false
	}

	return walk(int(ra[0]), int(rb[0]), step, func(i int) string {
		return string(rune(i)) //nolint:gosec // Values stay between the original rune endpoints.
	})
}

// walk is format of each integer from a to b, step apart, up or down; false past maxRangeValues.
func walk(a, b, step int, format func(int) string) ([]string, bool) {
	var values []string

	for i := a; (a <= b && i <= b) || (a > b && i >= b); {
		values = append(values, format(i))

		if a <= b {
			i += step
		} else {
			i -= step
		}

		if len(values) > maxRangeValues {
			return nil, false
		}
	}

	return values, true
}

// posixClasses are the [[:name:]] classes.
func posixClasses() map[string]func(rune) bool {
	return map[string]func(rune) bool{
		"alnum": func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) },
		"alpha": unicode.IsLetter, "digit": unicode.IsDigit, "lower": unicode.IsLower, "upper": unicode.IsUpper,
		"space": unicode.IsSpace, "punct": unicode.IsPunct,
		"word":   func(r rune) bool { return r == '_' || unicode.IsLetter(r) || unicode.IsDigit(r) },
		"xdigit": func(r rune) bool { return unicode.IsDigit(r) || (r >= 'a' && r <= 'f') || (r >= 'A' && r <= 'F') },
	}
}

// class parses a [...] class at pos; false when it is unclosed, and it is literal text.
//
//nolint:ireturn // the parser builds a tree of node implementations
func (p *parser) class() (node, bool) {
	i := p.pos + 1
	c := class{}

	if i < len(p.src) && (p.src[i] == '!' || p.src[i] == '^') {
		c.negated = true
		i++
	}

	first := true

	for i < len(p.src) {
		r := p.src[i]
		if r == ']' && !first {
			p.pos = i + 1

			return c, true
		}

		first = false

		if width := p.posixClass(&c, i); width > 0 {
			i += width

			continue
		}

		i = p.classRange(&c, i)
	}

	return nil, false
}

func (p *parser) classRange(c *class, i int) int {
	r := p.src[i]
	if r == '\\' && i+1 < len(p.src) {
		i++
		r = p.src[i]
	}

	if i+2 < len(p.src) && p.src[i+1] == '-' && p.src[i+2] != ']' {
		c.ranges = append(c.ranges, runeRange{r, p.src[i+2]})

		return i + classRangeWidth
	}

	c.ranges = append(c.ranges, runeRange{r, r})

	return i + 1
}

func (p *parser) posixClass(c *class, i int) int {
	if p.src[i] != '[' || i+1 >= len(p.src) || p.src[i+1] != ':' {
		return 0
	}

	name, width, ok := posixName(p.src[i:])
	if !ok {
		return 0
	}

	fn := posixClasses()[name]
	for r := range rune(latinLimit) {
		if fn(r) {
			c.ranges = append(c.ranges, runeRange{r, r})
		}
	}

	return width
}

// posixName reads `[:name:]` at the start of src and returns its name and rune width.
func posixName(src []rune) (string, int, bool) {
	for end := 2; end+1 < len(src); end++ {
		if src[end] == ':' && src[end+1] == ']' {
			name := string(src[2:end])
			_, ok := posixClasses()[name]

			return name, end + posixOpenWidth, ok
		}
	}

	return "", 0, false
}
