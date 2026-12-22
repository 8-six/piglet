package ctxwindow

import (
	"fmt"
	"slices"
	"strings"

	"github.com/8-six/piglin/frontend/style"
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

// Cells assigns the grid cells to rows by tokens, at least one each.
func (d Data) Cells(n int) []string {
	rows := d.ChartRows()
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
	Label   string `json:"label"`
	Tokens  int    `json:"tokens"`
	Preview []Item `json:"preview,omitempty"`
}

// Item is one of the biggest things of a category: a message, a file, a tool output.
type Item struct {
	Title   string `json:"title"`
	Tokens  int    `json:"tokens"`
	Excerpt string `json:"excerpt,omitempty"`
	// Path is the file holding the item's full text, which the reading page shows; "" when the extension saved none.
	Path string `json:"path,omitempty"`
}

// The ids of the rows that are not categories of the file.
const (
	IDBuffer = "buffer"
	IDFree   = "free"
	// IDCompacted is the category of the summary a compaction left.
	IDCompacted = "compacted"
)

// IDCustom is the id of the category of the extensions' tools, which the list labels "Extension tools".
const IDCustom = "custom"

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

// Known is d with the sum of its categories in place of a count of 0, which PiG gives before the first turn.
func (d Data) Known() Data {
	if d.Used > 0 {
		return d
	}

	for _, c := range d.Categories {
		d.Used += c.Tokens
	}

	d.Estimated = d.Estimated || d.Used > 0

	return d
}

// Free is the room left after the used tokens and the compaction buffer.
func (d Data) Free() int { return max(d.Window-d.Used-d.Buffer, 0) }

// Rows are the categories in display order, followed by the auto-compact buffer.
func (d Data) Rows() []Row {
	order := []string{"system", "instructions", "skills", "builtin", IDCustom, "calls", "output", "user", "assistant"}
	rows := make([]Row, 0, len(d.Categories)+1)

	for i, c := range d.Categories {
		label := c.Label
		if c.ID == IDCustom {
			label = "Extension tools"
		}

		rows = append(rows, Row{ID: c.ID, Label: label, Tokens: c.Tokens, Children: c.Children, Index: i})
	}

	slices.SortStableFunc(rows, func(a, b Row) int {
		rank := func(id string) int {
			if i := slices.Index(order, id); i >= 0 {
				return i
			}

			return len(order)
		}

		return rank(a.ID) - rank(b.ID)
	})

	if d.Buffer > 0 {
		rows = append(rows, Row{ID: IDBuffer, Label: "Auto-compact buffer", Tokens: d.Buffer, Index: -1})
	}

	return rows
}

// ChartRows are the categories, free space and compact buffer.
func (d Data) ChartRows() []Row {
	rows := d.Rows()
	if d.Window <= 0 {
		return rows
	}

	at := len(rows)
	if at > 0 && rows[at-1].ID == IDBuffer {
		at--
	}

	return slices.Insert(rows, at, Row{ID: IDFree, Label: "Free space", Tokens: d.Free(), Index: -1})
}

// Summary is "127.1k/272k (47%)" for the title, or the tokens alone when the window is unknown.
func (d Data) Summary() string {
	prefix := ""
	if d.Estimated {
		prefix = "~"
	}

	if d.Window <= 0 {
		return prefix + style.Short(d.Used)
	}

	share := style.Percent(d.Percent(d.Used, OfWindow))

	return fmt.Sprintf("%s%s/%s (%s)", prefix, style.Short(d.Used), style.Short(d.Window), share)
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
		fmt.Fprintf(&out, "%-22s %8s %6s\n", r.Label, style.Short(r.Tokens), style.Percent(d.Percent(r.Tokens, b)))

		for _, c := range r.Children {
			fmt.Fprintf(&out, "  %-20s %8s %6s\n", c.Label, style.Short(c.Tokens), style.Percent(d.Percent(c.Tokens, b)))
		}
	}

	note := ""
	if d.Estimated {
		note = "Token counts are approximate.\n"
	}

	fmt.Fprintf(&out, "Percentages are relative to the %s.\n%s", b.Name(), note)

	return out.String()
}
