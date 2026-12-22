package glob

import (
	"unicode"
)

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
