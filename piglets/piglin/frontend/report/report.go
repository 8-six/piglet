// Package report draws /tools, /cost and /prompts.
package report

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/keys"
	"github.com/8-six/piglin/frontend/style"
)

// Titles of the report screens, as the extension's overlay names them.
const (
	TitleTools   = "Tools"
	TitleCost    = "Cost"
	TitlePrompts = "Prompts"
)

const (
	pad = 1
)

// View is one report screen: the Tools, Cost or Prompts page.
type View struct {
	dialog.Pane

	Title  string
	Tools  []Tool
	Cost   *Cost
	Prompt string
}

// Open switches to title and scrolls to the top.
func (v *View) Open(title string) {
	*v = View{Title: title, Tools: v.Tools, Cost: v.Cost, Prompt: v.Prompt}
}

//nolint:gochecknoglobals // fixed hints and key table
var (
	viewHints = []dialog.Hint{dialog.HintScroll, dialog.HintPages, dialog.HintClose}
	plainKeys = map[string]dialog.Command{
		"j": dialog.CmdDown, "k": dialog.CmdUp, "g": dialog.CmdTop, "G": dialog.CmdBottom, " ": dialog.CmdPageDown,
	}
)

// Key handles a key press. Escape, enter and q close.
func (v *View) Key(input string) (closes, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return false, false
	}

	if k.Release {
		return false, true
	}

	cmd := dialog.Bind(k)
	if cmd == dialog.CmdClose || cmd == dialog.CmdSelect {
		return true, true
	}

	if k.Plain() {
		if k.Text == "q" {
			return true, true
		}

		if mapped, ok := plainKeys[k.Text]; ok {
			cmd = mapped
		}
	}

	v.Move(cmd)

	return false, true
}

// Render draws the screen centred in area, as tall as the body needs.
func (v *View) Render(palette style.Palette, area dialog.Area) dialog.Block {
	width, height := dialog.Size(area)
	text := dialog.PaneText(width, pad)

	var lines []string

	switch v.Title {
	case TitleTools:
		lines = toolsLines(palette, v.Tools, text)
	case TitleCost:
		lines = costLines(palette, v.Cost, text)
	case TitlePrompts:
		lines = promptLines(palette, v.Prompt, text)
	default:
	}

	v.Fit(len(lines), height)
	v.Scroll(0)

	block := dialog.Render(palette, width, dialog.Frame{
		Title: v.Title, Meta: dialog.ScrollInfo(palette, v.Offset(), v.Rows(), v.Total()),
		Parts: v.Visible(palette, lines, text, pad),
		Help:  dialog.HelpLine(palette, viewHints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(block))

	return dialog.Block{Lines: block, X: x, Y: y}
}

// pair puts left and right on one row, right-aligned in width; at least one space separates them.
func pair(left, right string, width int) string {
	gap := width - ansi.StringWidth(left) - ansi.StringWidth(right)

	return left + strings.Repeat(" ", max(gap, 1)) + right
}

// heading is a label followed by a rule that fills the rest of width.
func heading(palette style.Palette, label string, width int) string {
	rule := strings.Repeat(style.SectionSeparator, max(width-ansi.StringWidth(label)-1, 0))

	return palette.Fg(style.FgMoreSubtle, label) + " " + palette.Fg(style.Separator, rule)
}

// Cost is the Cost screen's data: the branch's token totals and the current model's prices per million tokens.
type Cost struct {
	Input          int     `json:"input,omitempty"`
	Output         int     `json:"output,omitempty"`
	CacheRead      int     `json:"cacheRead,omitempty"`
	CacheWrite     int     `json:"cacheWrite,omitempty"`
	Messages       int     `json:"messages,omitempty"`
	InputRate      float64 `json:"inputRate,omitempty"`
	OutputRate     float64 `json:"outputRate,omitempty"`
	CacheReadRate  float64 `json:"cacheReadRate,omitempty"`
	CacheWriteRate float64 `json:"cacheWriteRate,omitempty"`
	Extra          []Extra `json:"extra,omitempty"`
}

// Extra is the model usage that extensions recorded with appendUsage, for one kind such as "subagent".
type Extra struct {
	Kind   string  `json:"kind"`
	Calls  int     `json:"calls"`
	Tokens int     `json:"tokens,omitempty"`
	Cost   float64 `json:"cost,omitempty"`
}

const perMillion = 1e6 // prices are per million tokens

// rated reports whether the model has a per-token price.
func (c *Cost) rated() bool {
	return c != nil && (c.InputRate != 0 || c.OutputRate != 0 || c.CacheReadRate != 0 || c.CacheWriteRate != 0)
}

// priced reports whether the session has a price: the model has one, or an extension recorded a cost.
func (c *Cost) priced() bool {
	return c.rated() || c.extraCost() > 0
}

// extraCost is the dollars of the model usage extensions recorded.
func (c *Cost) extraCost() float64 {
	if c == nil {
		return 0
	}

	var sum float64

	for _, e := range c.Extra {
		sum += e.Cost
	}

	return sum
}

// cost is the spend in dollars, extensions' recorded usage included.
func (c *Cost) cost() float64 {
	if c == nil {
		return 0
	}

	return (float64(c.Input)*c.InputRate+float64(c.Output)*c.OutputRate+
		float64(c.CacheRead)*c.CacheReadRate+float64(c.CacheWrite)*c.CacheWriteRate)/perMillion + c.extraCost()
}

// costLines is the Cost page: tokens, price and cost by kind.
func costLines(palette style.Palette, c *Cost, width int) []string {
	if c == nil {
		c = &Cost{}
	}

	rows := []string{heading(palette, "Tokens and cost", width)}

	kinds := []struct {
		label  string
		tokens int
		rate   float64
	}{
		{"Input", c.Input, c.InputRate},
		{"Output", c.Output, c.OutputRate},
		{"Cache read", c.CacheRead, c.CacheReadRate},
		{"Cache write", c.CacheWrite, c.CacheWriteRate},
	}

	figures := make([]string, len(kinds))

	for _, withRate := range []bool{true, false} { // the rates go from every row when one row has no room for its own
		fits := true

		for i, k := range kinds {
			figures[i] = c.figures(k.tokens, k.rate, withRate)
			fits = fits && ansi.StringWidth(k.label+figures[i]) < width
		}

		if fits {
			break
		}
	}

	for i, k := range kinds {
		rows = append(rows, pair(palette.Fg(style.FgSubtle, k.label), palette.Fg(style.FgBase, figures[i]), width))
	}

	for _, e := range c.Extra {
		label := palette.Fg(style.FgSubtle, extraLabel(e.Kind))
		rows = append(rows, pair(label, palette.Fg(style.FgBase, extraText(e)), width))
	}

	rows = append(rows, "", pair(palette.Fg(style.FgBase, "Total"), costText(palette, c), width), "")

	for _, row := range rowtext.Wrap(rowtext.Plural(c.Messages, "assistant message")+" on this branch.", width) {
		rows = append(rows, palette.Fg(style.FgMoreSubtle, row))
	}

	if !c.rated() {
		for _, row := range rowtext.Wrap("The model has no per-token price (billed by plan).", width) {
			rows = append(rows, palette.Fg(style.TextMuted, row))
		}
	}

	return rows
}

// figures are the tokens of a kind and what they cost, with the price of a million between them when asked for.
func (c *Cost) figures(tokens int, rate float64, withRate bool) string {
	text := style.Short(tokens)
	if !c.rated() {
		return text
	}

	if withRate {
		text += fmt.Sprintf(" %s $%.2f/M", style.Times, rate)
	}

	return text + fmt.Sprintf(" = $%.2f", float64(tokens)*rate/perMillion)
}

// extraLabel names a usage kind on the Cost page: "subagent" reads "Subagents".
func extraLabel(kind string) string {
	if kind == "" {
		return kind
	}

	return strings.ToUpper(kind[:1]) + kind[1:] + "s"
}

// callCount is "1 call" or "2 calls".
func callCount(n int) string {
	if n == 1 {
		return "1 call"
	}

	return fmt.Sprintf("%d calls", n)
}

// extraText is a usage kind's calls, tokens and, when priced, cost.
func extraText(e Extra) string {
	text := fmt.Sprintf("%s %s %s tokens", callCount(e.Calls), style.DetailSeparator, style.Short(e.Tokens))
	if e.Cost > 0 {
		text += fmt.Sprintf(" = $%.2f", e.Cost)
	}

	return text
}

// costText is the session's cost in dollars, or an em dash for a model without a per-token price.
func costText(palette style.Palette, c *Cost) string {
	if !c.priced() {
		return palette.Fg(style.TextMuted, style.EmDash)
	}

	return palette.Fg(style.Primary, fmt.Sprintf("$%.2f", c.cost()))
}

// promptLines is the Prompts page: the system prompt, wrapped, blank lines kept.
func promptLines(palette style.Palette, text string, width int) []string {
	var rows []string

	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			rows = append(rows, "")

			continue
		}

		for wrapped := range strings.SplitSeq(ansi.Wrap(line, max(width, 1), ""), "\n") {
			rows = append(rows, palette.Fg(style.FgBase, wrapped))
		}
	}

	return rows
}

// Tool is a row of /tools.
type Tool struct {
	Name   string `json:"name"`
	Source string `json:"source,omitempty"`
	Active bool   `json:"active,omitempty"`
	Tokens int    `json:"tokens,omitempty"`
	Calls  int    `json:"calls,omitempty"`
}

// toolsLines is the Tools page.
func toolsLines(palette style.Palette, tools []Tool, width int) []string {
	bySource := map[string][]Tool{}

	for _, t := range tools {
		source := cmp.Or(t.Source, "builtin")
		bySource[source] = append(bySource[source], t)
	}

	if len(bySource) == 0 {
		return []string{palette.Fg(style.FgSubtle, "No tools.")}
	}

	legend := palette.Fg(style.Success, icon.Current.String()) + " " + palette.Fg(style.FgMoreSubtle, "active") +
		"  " + palette.Fg(style.FgMoreSubtle, icon.Pending.String()) + " " + palette.Fg(style.FgMoreSubtle, "inactive")
	rows := []string{legend, ""}

	for i, source := range slices.Sorted(maps.Keys(bySource)) {
		if i > 0 {
			rows = append(rows, "")
		}

		rows = append(rows, heading(palette, source, width))

		group := bySource[source]
		slices.SortFunc(group, func(a, b Tool) int { return cmp.Compare(a.Name, b.Name) })

		for _, t := range group {
			mark, name := palette.Fg(style.Success, icon.Current.String()), palette.Fg(style.FgBase, t.Name)
			if !t.Active {
				mark, name = palette.Fg(style.FgMoreSubtle, icon.Pending.String()), palette.Fg(style.FgMoreSubtle, t.Name)
			}

			right := style.Short(t.Tokens)
			if t.Calls > 0 {
				right = callCount(t.Calls) + "  " + right
			}

			rows = append(rows, pair(mark+" "+name, palette.Fg(style.FgSubtle, right), width))
		}
	}

	return rows
}
