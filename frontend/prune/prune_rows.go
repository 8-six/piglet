package prune

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

// The widths of the label columns of the Pruning section, and the narrowest cap bar worth drawing.
const (
	labelWidth = 10
	indent     = 2
	minCapBar  = 8
)

// Lines is the Pruning section of the Context overlay, width cells wide: what pruning saved by kind, what waits, the
// cache with a live age, the gate's reason and the context cap. It is empty when the extension reported nothing.
func Lines(palette style.Palette, d Data, now time.Time, width int) []string {
	if !d.Shown() {
		return nil
	}

	lines := []string{dialog.SectionHeader(palette, "Pruning", width)}
	row := func(label, value string) {
		lines = append(lines, dialog.ValueLine(palette, label, value, width, style.FgBase))
	}

	row("Status", d.Status())
	row("Saved", fmt.Sprintf("%s tokens over %d requests", style.Short(d.Applied.Tokens), d.Requests))

	for _, kind := range Kinds {
		if tokens := d.Saved(kind.ID); tokens > 0 {
			value := style.Short(tokens) + " tokens"
			nested := dialog.ValueLine(palette, kind.Label, value, width-indent, style.FgMostSubtle)
			lines = append(lines, strings.Repeat(" ", indent)+nested)
		}
	}

	row("Last", style.Short(d.Applied.LastRequest)+" tokens left out of the last request")
	row("Pending", fmt.Sprintf("%d results, %s tokens", d.Pending.Results, style.Short(d.Pending.Tokens)))
	row("Cache", d.CacheLine(now))

	if d.Decision.Reason != "" {
		row("Gate", d.Decision.Reason)
	}

	if d.Cap.Enabled {
		lines = append(lines, capLines(palette, d, width)...)
	}

	return lines
}

// Status is whether pruning acts now, in words.
func (d Data) Status() string {
	switch {
	case d.Paused:
		return "paused (/prune on to resume)"
	case !d.Enabled:
		return "off"
	default:
		return "on"
	}
}

// capLines are the cap's figures and its bar, filled to the share of the cap in use and coloured like any limit.
func capLines(palette style.Palette, d Data, width int) []string {
	c := d.Cap
	figures := style.Short(c.Used) + "/" + style.Short(c.MaxTokens)

	switch {
	case c.Compacting:
		figures += ", compacting"
	case !c.Active:
		figures += ", the window is smaller"
	default:
	}

	room := max(width-labelWidth-ansi.StringWidth(style.Percent(c.Percent))-1, 0)
	line := dialog.ValueLine(palette, "Cap", figures, width, style.FgBase)

	if room < minCapBar {
		return []string{line}
	}

	return []string{
		line,
		strings.Repeat(" ", labelWidth) + style.Bar(palette, c.Percent, room, style.LimitToken(c.Percent)) + " " +
			palette.Bold(style.FgBase, style.Percent(c.Percent)),
	}
}
