// Package glob is a Go port of the matching rules of micromatch/picomatch (JavaScript): `*`, `**`, `?`, character
// classes, nested `{a,b}` braces and `{1..3}` ranges, and the extglobs `@(a|b)`, `!(a)`, `+(a)`, `*(a)` and `?(a)`. A
// pattern matches the whole input. A leading `!` negates the whole pattern.
//
// Matching walks the pattern once over a set of input positions, so its cost is polynomial in the input length whatever
// the pattern; no regular expression and no backtracking are involved.
package glob
