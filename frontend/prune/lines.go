package prune

import (
	"fmt"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/format"
	"github.com/8-six/truffle/frontend/states"
	"github.com/8-six/truffle/frontend/style"
)

// The widths of the label columns of the Pruning section, and the narrowest cap bar worth drawing.
const (
	labelWidth = 10
	indent     = 2
	minCapBar  = 8
	barGaps    = 2 // the blanks before and after the cap bar
)

// Lines is the Pruning section of the Context overlay, width cells wide: what pruning saved by kind, what waits, the
// cache with a live age, the gate's reason and the context cap. It is empty when the extension reported nothing.
//
//nolint:cyclop,gocognit,funlen // one report pane assembling its rows
func Lines(palette style.Palette, d Data, now time.Time, width int) []string {
	if !d.Shown() {
		return nil
	}

	lines := []string{dialog.SectionHeader(palette, "Pruning", width)}
	row := func(label, value string) {
		lines = append(lines, dialog.Fields(palette, label, value, labelWidth, width, style.FgBase)...)
	}

	row("Status", d.Status())
	row("Saved", fmt.Sprintf("%s tokens over %d requests", style.Short(d.Applied.Tokens), d.Requests))

	for _, kind := range Kinds {
		if tokens := d.Saved(kind.ID); tokens > 0 {
			value := style.Short(tokens) + " tokens"

			for _, line := range dialog.Fields(palette, kind.Label, value, labelWidth-indent, width-indent, style.FgSubtle) {
				lines = append(lines, strings.Repeat(" ", indent)+line)
			}
		}
	}

	if d.Applied.RebuildCost > 0 || d.Applied.NetSavings != 0 {
		row("Rebuild", style.Short(d.Applied.RebuildCost)+" tokens paid")
		row("Net", style.Short(d.Applied.NetSavings)+" tokens")
	}

	row("Last", style.Short(d.Applied.LastRequest)+" tokens left out of the last request")
	row("Pending", fmt.Sprintf("%d results, %s tokens", d.Pending.Results, style.Short(d.Pending.Tokens)))

	if d.Compress.Queued > 0 {
		row("Queued", fmt.Sprintf("%d compress results, %s tokens", d.Compress.Queued, style.Short(d.Compress.QueuedTokens)))
	}

	row("Cache", d.CacheLine(now))

	if d.Profile.Name != "" {
		row("Price", profileLine(d.Profile))
	}

	if d.Decision.Reason != "" {
		row("Gate", d.Decision.Reason)
	}

	if d.decisionNumbers() != "" {
		row("Gate cost", d.decisionNumbers())
	}

	if d.Nudge.Count > 0 {
		row("Nudge", fmt.Sprintf("%d so far, last at %s tokens", d.Nudge.Count, style.Short(d.Nudge.LastTokens)))
	}

	if d.settingsErrors() != "" {
		lines = append(lines, states.Error(palette, "Settings", d.settingsErrors(), width)...)
	}

	if d.Cap.Enabled {
		lines = append(lines, capLines(palette, d, width)...)
	}

	return lines
}

// profileLine is the price source, read/write multiples and TTL with whether it was observed.
func profileLine(p Profile) string {
	ttl := time.Duration(p.TTLSeconds) * time.Second

	observed := "default"
	if p.TTLObserved {
		observed = "observed"
	}

	line := p.Name
	if p.Read != 0 || p.Write != 0 {
		line += fmt.Sprintf(" · read %.3g · write %.3g", p.Read, p.Write)
	}

	if ttl > 0 {
		line += " · TTL " + format.Duration(ttl) + " (" + observed + ")"
	}

	return line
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

func (d Data) decisionNumbers() string {
	dec := d.Decision
	if dec.Horizon == 0 && dec.Removed == 0 && dec.Tail == 0 && dec.Saving == 0 && dec.Rebuild == 0 {
		return ""
	}

	line := fmt.Sprintf("horizon %d · removed %s · tail %s · margin %.2g · saving %.0f · rebuild %.0f",
		dec.Horizon, style.Short(dec.Removed), style.Short(dec.Tail), dec.Margin, dec.Saving, dec.Rebuild)
	if dec.RebuildCost > 0 {
		line += fmt.Sprintf(" · paid %d", dec.RebuildCost)
	}

	return line
}

func (d Data) settingsErrors() string {
	if len(d.Settings.Errors) > 0 {
		return strings.Join(d.Settings.Errors, "; ")
	}

	return strings.Join(d.Settings.UnknownKeys, "; ")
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

	room := max(width-labelWidth-ansi.StringWidth(style.Percent(c.Percent))-barGaps, 0)
	lines := dialog.Fields(palette, "Cap", figures, labelWidth, width, style.FgBase)

	if room < minCapBar {
		return lines
	}

	bar := style.Bar(palette, c.Percent, room, style.LimitToken(c.Percent))

	return append(lines, strings.Repeat(" ", labelWidth+1)+bar+
		" "+palette.Bold(style.FgBase, style.Percent(c.Percent)))
}
