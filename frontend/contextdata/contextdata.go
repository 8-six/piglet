// Package contextdata is the context window's split by category as the crush extension writes it in the live file's
// "context" object, and the pure arithmetic the Context overlay draws from it: rows, cells of the grid, percentages and
// the plain-text table.
package contextdata

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
)

// Data is the window split into categories. Free space is what the window keeps beyond Used and Buffer.
type Data struct {
	Model     string `json:"model,omitempty"`
	Window    int    `json:"window"`
	Used      int    `json:"used"`
	Estimated bool   `json:"estimated,omitempty"` // PiG gave no count, so Used is the sum of the estimates
	// Buffer is the room reserved for the next compaction.
	Buffer     int        `json:"buffer,omitempty"`
	Categories []Category `json:"categories"`
}

// Category is one slice of the window, with sub-rows and the biggest items for the preview page.
type Category struct {
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	Tokens   int     `json:"tokens"`
	Children []Child `json:"children,omitempty"`
	Preview  []Item  `json:"preview,omitempty"`
}

// Child is a sub-row, such as one tool of the tool output.
type Child struct {
	Label  string `json:"label"`
	Tokens int    `json:"tokens"`
}

// Item is one of the biggest things of a category: a message, a file, a tool output.
type Item struct {
	Title   string `json:"title"`
	Tokens  int    `json:"tokens"`
	Excerpt string `json:"excerpt,omitempty"`
}

// The ids of the rows that are not categories of the file.
const (
	IDBuffer = "buffer"
	IDFree   = "free"
	// IDCompacted is the category of the summary a compaction left.
	IDCompacted = "compacted"
)

// Row is one line of the category list.
type Row struct {
	ID       string
	Label    string
	Tokens   int
	Children []Child
	// Index is the position in Data.Categories, -1 for the buffer and free space, which have no preview.
	Index int
}

// Empty reports whether there is nothing to show.
func (d Data) Empty() bool { return d.Window <= 0 && len(d.Categories) == 0 }

// Free is the room left after the used tokens and the compaction buffer.
func (d Data) Free() int { return max(d.Window-d.Used-d.Buffer, 0) }

// Rows are the categories, then the auto-compact buffer and the free space.
func (d Data) Rows() []Row {
	rows := make([]Row, 0, len(d.Categories)+2) //nolint:mnd // the buffer and the free space

	for i, c := range d.Categories {
		rows = append(rows, Row{ID: c.ID, Label: c.Label, Tokens: c.Tokens, Children: c.Children, Index: i})
	}

	if d.Buffer > 0 {
		rows = append(rows, Row{ID: IDBuffer, Label: "Auto-compact buffer", Tokens: d.Buffer, Index: -1})
	}

	if d.Window > 0 {
		rows = append(rows, Row{ID: IDFree, Label: "Free space", Tokens: d.Free(), Index: -1})
	}

	return rows
}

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
	if n <= 0 || len(rows) == 0 {
		return nil
	}

	// The buffer sits at the end of the window, after the free space.
	slices.SortStableFunc(rows, func(a, b Row) int {
		switch {
		case a.ID == IDBuffer && b.ID != IDBuffer:
			return 1
		case b.ID == IDBuffer && a.ID != IDBuffer:
			return -1
		default:
			return 0
		}
	})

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

// Short writes a token count: 842, 1.1k, 127.1k, 272k, 1.2M.
func Short(n int) string {
	switch {
	case n >= 1_000_000: //nolint:mnd // a million
		return trim(fmt.Sprintf("%.1f", float64(n)/1e6)) + "M" //nolint:mnd // a million
	case n >= 1_000: //nolint:mnd // a thousand
		return trim(fmt.Sprintf("%.1f", float64(n)/1e3)) + "k" //nolint:mnd // a thousand
	default:
		return strconv.Itoa(n)
	}
}

func trim(s string) string { return strings.TrimSuffix(s, ".0") }

// Percent formats a percentage: 47%, 0.4%.
func Percent(p float64) string {
	if p > 0 && p < 1 {
		return fmt.Sprintf("%.1f%%", p)
	}

	return fmt.Sprintf("%.0f%%", p)
}

// Summary is "127.1k/272k (47%)" for the title, or the tokens alone when the window is unknown.
func (d Data) Summary() string {
	if d.Window <= 0 {
		return Short(d.Used)
	}

	return fmt.Sprintf("%s/%s (%s)", Short(d.Used), Short(d.Window), Percent(d.Percent(d.Used, OfWindow)))
}

// Text is the table as plain text, for the clipboard.
func (d Data) Text(b Basis) string {
	var out strings.Builder

	title := "Context"
	if d.Model != "" {
		title += " " + d.Model
	}

	fmt.Fprintf(&out, "%s %s\n", title, d.Summary())

	for _, r := range d.Rows() {
		fmt.Fprintf(&out, "%-22s %8s %6s\n", r.Label, Short(r.Tokens), Percent(d.Percent(r.Tokens, b)))

		for _, c := range r.Children {
			fmt.Fprintf(&out, "  %-20s %8s %6s\n", c.Label, Short(c.Tokens), Percent(d.Percent(c.Tokens, b)))
		}
	}

	note := ""
	if d.Estimated {
		note = "Token counts are approximate.\n"
	}

	fmt.Fprintf(&out, "Percentages are relative to the %s.\n%s", b.Name(), note)

	return out.String()
}
