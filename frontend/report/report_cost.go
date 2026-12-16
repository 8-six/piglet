package report

import (
	"fmt"

	"github.com/8-six/pig-crush/frontend/style"
)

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
}

const perMillion = 1e6 // prices are per million tokens

// priced reports whether the model has a per-token price.
func (c *Cost) priced() bool {
	return c != nil && (c.InputRate != 0 || c.OutputRate != 0 || c.CacheReadRate != 0 || c.CacheWriteRate != 0)
}

// cost is the spend in dollars.
func (c *Cost) cost() float64 {
	if c == nil {
		return 0
	}

	return (float64(c.Input)*c.InputRate + float64(c.Output)*c.OutputRate +
		float64(c.CacheRead)*c.CacheReadRate + float64(c.CacheWrite)*c.CacheWriteRate) / perMillion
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

	for _, k := range kinds {
		right := style.Short(k.tokens)
		if c.priced() {
			right = fmt.Sprintf("%s %s $%.2f/M = $%.2f", right, style.Times, k.rate, float64(k.tokens)*k.rate/perMillion)
		}

		rows = append(rows, pair(palette.Fg(style.FgSubtle, k.label), palette.Fg(style.FgBase, right), width))
	}

	rows = append(rows, "", pair(palette.Fg(style.FgBase, "Total"), costText(palette, c), width), "",
		palette.Fg(style.FgMoreSubtle, fmt.Sprintf("%d assistant messages on this branch.", c.Messages)))

	if !c.priced() {
		rows = append(rows, palette.Fg(style.FgMoreSubtle, "The model has no per-token price (billed by plan)."))
	}

	return rows
}

// costText is the session's cost in dollars, or "by plan" for a model without a per-token price.
func costText(palette style.Palette, c *Cost) string {
	if !c.priced() {
		return palette.Fg(style.FgSubtle, "by plan")
	}

	return palette.Fg(style.Primary, fmt.Sprintf("$%.2f", c.cost()))
}
