package glob

import "testing"

func TestNode_EveryKindIsMatched(t *testing.T) {
	m := &matcher{in: []rune("a"), opts: Path}

	for _, n := range []node{
		literal{'a'},
		anyRune{},
		star{},
		globstar{},
		class{ranges: []runeRange{{'a', 'a'}}},
		alternation{[][]node{{literal{'a'}}}},
		repeat{min: 1, max: 1, seqs: [][]node{{literal{'a'}}}},
		negation{[][]node{{literal{'b'}}}},
	} {
		n.isNode()

		if !m.step(n, m.single(0))[1] {
			t.Errorf("%T did not consume the input", n)
		}
	}
}
