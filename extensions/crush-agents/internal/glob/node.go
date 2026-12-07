package glob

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
