package trufflecore

import (
	"fmt"
	"strconv"

	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
)

// contextRows is the /context screen: the model, the window split by category, plan usage, the session's tokens and the
// prompt's parts.
func contextRows(p rowtext.Paint, r report, width int) []string {
	model := r.Model
	if r.Provider != "" {
		model = r.Provider + "/" + model
	}

	head := p.Do(rowtext.TokenAccent, rowtext.GlyphModel+" ") + p.Do(rowtext.TokenText, model)
	if r.Thinking != "" && r.Thinking != "off" {
		head += p.Do(rowtext.TokenDim, " "+rowtext.GlyphSeparator+" thinking ") + p.Do(rowtext.TokenMuted, r.Thinking)
	}

	rows := []string{head, "", rowtext.Heading(p, "Context", width)}

	if r.Window > 0 {
		pct := float64(r.Used) * percentOf / float64(r.Window)
		rows = append(rows, rowtext.Pair(p.Do(rowtext.TokenMuted, "Window"), p.Do(rowtext.TokenText,
			fmt.Sprintf("%s of %s (%.0f%%)", rowtext.Count(r.Used), rowtext.Count(r.Window), pct)), width))
	}

	for _, s := range r.breakdown() {
		rows = append(rows, rowtext.Pair(p.Do(s.Token, rowtext.GlyphOn+" ")+p.Do(rowtext.TokenText, s.Label),
			p.Do(rowtext.TokenMuted, rowtext.Count(s.Tokens)), width))
	}

	rows = append(rows, quotaRows(p, r, width)...)
	rows = append(rows, "", rowtext.Heading(p, "Session", width))
	rows = append(rows, sessionRows(p, r, width)...)
	rows = append(rows, "", rowtext.Heading(p, "Prompt", width))
	rows = append(rows, promptSummaryRows(p, r, width)...)

	return append(rows, "", p.Do(rowtext.TokenDim, "Parts other than the total are estimates (4 characters per token)."))
}

// sessionRows are the session's token totals and its cost.
func sessionRows(p rowtext.Paint, r report, width int) []string {
	count := func(label string, n int) string {
		return rowtext.Pair(p.Do(rowtext.TokenMuted, label), p.Do(rowtext.TokenText, rowtext.Count(n)), width)
	}

	return []string{
		count("Input", r.Totals.Input), count("Output", r.Totals.Output), count("Cache read", r.Totals.CacheRead),
		count("Cache write", r.Totals.CacheWrite),
		rowtext.Pair(p.Do(rowtext.TokenMuted, "Cost"), costText(p, r), width),
	}
}

// promptSummaryRows count the active tools, the MCP servers and the skills of the prompt.
func promptSummaryRows(p rowtext.Paint, r report, width int) []string {
	active, tokens, mcpTools := 0, 0, 0

	for _, t := range r.Prompt.tools {
		if !t.Active {
			continue
		}

		active++
		tokens += t.Tokens

		if t.MCP {
			mcpTools++
		}
	}

	servers := rowtext.Plural(r.Prompt.mcpServers(), "server") + ", " + rowtext.Plural(mcpTools, "tool")
	skills := strconv.Itoa(len(r.Prompt.skillItems))

	return []string{
		rowtext.Pair(p.Do(rowtext.TokenMuted, "Tools"),
			p.Do(rowtext.TokenText, fmt.Sprintf("%d active, %s tokens", active, rowtext.Count(tokens))), width),
		rowtext.Pair(p.Do(rowtext.TokenMuted, "MCP"), p.Do(rowtext.TokenText, servers), width),
		rowtext.Pair(p.Do(rowtext.TokenMuted, "Skills"), p.Do(rowtext.TokenText, skills), width),
	}
}

// quotaRows lists the plan windows; nothing when no provider published any.
func quotaRows(p rowtext.Paint, r report, width int) []string {
	if r.Quota == nil {
		return nil
	}

	rows := []string{"", rowtext.Heading(p, "Plan usage", width)}

	for _, w := range r.Quota.Windows {
		right := fmt.Sprintf("%.0f%%", w.Used)

		if w.ResetsAt > 0 {
			right += " " + rowtext.GlyphSeparator + " " + rowtext.Until(r.Now, w.ResetsAt)
		}

		rows = append(rows, rowtext.Pair(p.Do(rowtext.TokenMuted, w.Label), p.Do(rowtext.TokenText, right), width))
	}

	return rows
}
