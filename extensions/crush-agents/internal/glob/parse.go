package glob

import (
	"strconv"
	"strings"
	"unicode"
)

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
