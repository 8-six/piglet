package ctxwindow

import (
	"slices"
)

// Basis is what a percentage is relative to.
type Basis int

// The two bases: the whole window, or the content (what is used).
const (
	OfWindow Basis = iota
	OfContent
)

// Toggled is the other basis.
func (b Basis) Toggled() Basis {
	if b == OfWindow {
		return OfContent
	}

	return OfWindow
}

// Name is how the basis reads in the footer.
func (b Basis) Name() string {
	if b == OfContent {
		return "content"
	}

	return "window"
}

// Percent is tokens as a percentage of the basis; 0 when the basis is empty.
func (d Data) Percent(tokens int, b Basis) float64 {
	base := d.Window
	if b == OfContent {
		base = d.Used
	}

	if base <= 0 {
		return 0
	}

	return float64(tokens) * 100 / float64(base)
}

// Cells assigns each of n cells of the grid to a row id, in row order: every row owns at least one cell when it has
// tokens, and the rest follow the tokens (largest remainder). The grid stands for the window, or for the content when
// the window is unknown.
func (d Data) Cells(n int) []string {
	rows := d.Rows()
	if d.Window > 0 {
		at := len(rows)
		if at > 0 && rows[at-1].ID == IDBuffer {
			at--
		}

		rows = slices.Insert(rows, at, Row{ID: IDFree, Tokens: d.Free(), Index: -1})
	}

	if n <= 0 || len(rows) == 0 {
		return nil
	}

	total := 0
	for _, r := range rows {
		total += r.Tokens
	}

	if total <= 0 {
		return nil
	}

	counts := apportion(rows, total, n)
	out := make([]string, 0, n)

	for i, r := range rows {
		for range counts[i] {
			out = append(out, r.ID)
		}
	}

	return out
}

// apportion splits n cells over the rows by tokens, at least one for a row with tokens.
func apportion(rows []Row, total, n int) []int {
	counts := make([]int, len(rows))
	remainders := make([]float64, len(rows))
	given := 0

	for i, r := range rows {
		exact := float64(r.Tokens) * float64(n) / float64(total)
		counts[i] = int(exact)
		remainders[i] = exact - float64(counts[i])

		if r.Tokens > 0 && counts[i] == 0 {
			counts[i], remainders[i] = 1, -1
		}

		given += counts[i]
	}

	for ; given < n; given++ {
		counts[argmax(remainders)]++
	}

	for ; given > n; given-- {
		counts[argmax(floats(counts))]--
	}

	return counts
}

// argmax is the index of the first largest value; a value taken is set to -1 so the next call picks another.
func argmax(values []float64) int {
	best := 0

	for i := range values {
		if values[i] > values[best] {
			best = i
		}
	}

	values[best] = -1

	return best
}

func floats(counts []int) []float64 {
	out := make([]float64, len(counts))
	for i, c := range counts {
		out[i] = float64(c)
	}

	return out
}

// CellTokens is how many tokens one of n cells stands for.
func (d Data) CellTokens(n int) int {
	if n <= 0 {
		return 0
	}

	base := d.Window
	if base <= 0 {
		base = d.Used
	}

	return base / n
}
