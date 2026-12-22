package glob

import (
	"strconv"
	"strings"
)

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
