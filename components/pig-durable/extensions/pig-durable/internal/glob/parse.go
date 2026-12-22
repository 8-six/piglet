package glob

import (
	"strings"
)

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
