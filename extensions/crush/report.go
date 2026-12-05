package crush

import (
	"cmp"
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"time"
)

// Theme tokens of PiG's theme the screens paint with.
const (
	tokenMuted   = "muted"
	tokenDim     = "dim"
	tokenText    = "text"
	tokenAccent  = "accent"
	tokenSuccess = "success"
	tokenBorder  = "borderMuted"
	tokenError   = "error"
	tokenWarning = "warning"
)

const (
	thousand    = 1_000
	million     = 1_000_000
	perMillion  = 1e6 // prices are per million tokens
	percentOf   = 100
	hoursInDay  = 24
	hoursInWeek = 7 * hoursInDay
)

// paint colours text with a theme token; the zero painter leaves it plain.
type paint func(token, text string) string

func (p paint) do(token, text string) string {
	if p == nil {
		return text
	}

	return p(token, text)
}

// totals are the tokens the branch's assistant messages reported.
type totals struct {
	Input, Output, CacheRead, CacheWrite, Messages int
}

// rates are the model's prices in dollars per million tokens; all zero for a model billed by plan.
type rates struct {
	Input, Output, CacheRead, CacheWrite float64
}

// report is everything the /context, /tools and /cost screens show.
type report struct {
	Model, Provider, Thinking string
	// Used is PiG's token count in context, Window the model's window; Known is false while PiG lacks the count.
	Used, Window int
	Known        bool

	Prompt prompt
	Usage  *planUsage
	Totals totals
	Rates  rates
	Calls  map[string]int // tool calls on the branch, by tool name
	Now    time.Time
}

func (r report) priced() bool { return r.Rates != rates{} }

// cost is the spend in dollars.
func (r report) cost() float64 {
	t, k := r.Totals, r.Rates

	return (float64(t.Input)*k.Input + float64(t.Output)*k.Output +
		float64(t.CacheRead)*k.CacheRead + float64(t.CacheWrite)*k.CacheWrite) / perMillion
}

// part is one category of the context window.
type part struct {
	Label  string
	Tokens int
	Token  string // theme token of its dot
}

// breakdown splits the window into categories. Only the total comes from PiG; the parts are estimates, and Messages
// is what remains of the total after them.
func (r report) breakdown() []part {
	var system, mcp int

	for _, t := range r.Prompt.tools {
		switch {
		case !t.Active:
		case t.MCP:
			mcp += t.Tokens
		default:
			system += t.Tokens
		}
	}

	prompt := max(estimate(r.Prompt.text)-r.Prompt.skillTokens-r.Prompt.memory, 0)
	fixed := prompt + system + mcp + r.Prompt.skillTokens + r.Prompt.memory

	used := fixed
	if r.Known {
		used = r.Used
	}

	parts := []part{
		{"Messages", max(used-fixed, 0), tokenAccent},
		{"System tools", system, tokenText},
		{"System prompt", prompt, tokenSuccess},
		{"Skills", r.Prompt.skillTokens, tokenAccent},
		{"MCP server tools", mcp, tokenMuted},
		{"Memory files", r.Prompt.memory, tokenMuted},
	}

	if r.Window > 0 {
		parts = append(parts, part{"Free space", max(r.Window-max(used, fixed), 0), tokenDim})
	}

	return slices.DeleteFunc(parts, func(s part) bool { return s.Tokens == 0 })
}

// contextRows is the /context screen: the model, the window split by category, plan usage, the session's tokens
// and the prompt's parts.
func contextRows(p paint, r report, width int) []string {
	model := r.Model
	if r.Provider != "" {
		model = r.Provider + "/" + model
	}

	head := p.do(tokenAccent, "◇ ") + p.do(tokenText, model)
	if r.Thinking != "" && r.Thinking != "off" {
		head += p.do(tokenDim, " · thinking ") + p.do(tokenMuted, r.Thinking)
	}

	rows := []string{head, "", heading(p, "Context", width)}

	if r.Window > 0 {
		pct := float64(r.Used) * percentOf / float64(r.Window)
		rows = append(rows, pair(p.do(tokenMuted, "Window"), p.do(tokenText, fmt.Sprintf("%s of %s (%.0f%%)",
			count(r.Used), count(r.Window), pct)), width))
	}

	for _, s := range r.breakdown() {
		rows = append(rows, pair(p.do(s.Token, "● ")+p.do(tokenText, s.Label), p.do(tokenMuted, count(s.Tokens)), width))
	}

	rows = append(rows, usageRows(p, r, width)...)
	rows = append(rows, "", heading(p, "Session", width))
	rows = append(rows,
		pair(p.do(tokenMuted, "Input"), p.do(tokenText, count(r.Totals.Input)), width),
		pair(p.do(tokenMuted, "Output"), p.do(tokenText, count(r.Totals.Output)), width),
		pair(p.do(tokenMuted, "Cache read"), p.do(tokenText, count(r.Totals.CacheRead)), width),
		pair(p.do(tokenMuted, "Cache write"), p.do(tokenText, count(r.Totals.CacheWrite)), width),
		pair(p.do(tokenMuted, "Cost"), costText(p, r), width),
		"", heading(p, "Prompt", width),
	)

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

	rows = append(rows,
		pair(p.do(tokenMuted, "Tools"), p.do(tokenText, fmt.Sprintf("%d active, %s tokens", active, count(tokens))), width),
		pair(p.do(tokenMuted, "MCP"), p.do(tokenText, plural(len(r.Prompt.mcps()), "server")+", "+plural(mcpTools, "tool")),
			width),
		pair(p.do(tokenMuted, "Skills"), p.do(tokenText, strconv.Itoa(len(r.Prompt.skills))), width),
		"", p.do(tokenDim, "Parts other than the total are estimates (4 characters per token)."),
	)

	return rows
}

// usageRows lists the plan limits; nothing when no provider published them.
func usageRows(p paint, r report, width int) []string {
	if r.Usage == nil || len(r.Usage.Limits) == 0 {
		return nil
	}

	rows := []string{"", heading(p, "Plan usage", width)}

	for _, l := range r.Usage.Limits {
		right := fmt.Sprintf("%.0f%%", l.Utilization)

		if l.ResetsAt > 0 {
			right += " · " + until(r.Now, l.ResetsAt)
		}

		rows = append(rows, pair(p.do(tokenMuted, l.Label), p.do(tokenText, right), width))
	}

	return rows
}

// toolRows is the /tools screen: every tool by source, with its declaration size and call count.
func toolRows(p paint, r report, width int) []string {
	bySource := map[string][]tool{}

	for _, t := range r.Prompt.tools {
		source := cmp.Or(t.Source, "builtin")
		bySource[source] = append(bySource[source], t)
	}

	if len(bySource) == 0 {
		return []string{p.do(tokenMuted, "No tools.")}
	}

	var rows []string

	for _, source := range slices.Sorted(maps.Keys(bySource)) {
		if len(rows) > 0 {
			rows = append(rows, "")
		}

		rows = append(rows, heading(p, source, width))

		tools := bySource[source]
		slices.SortFunc(tools, func(a, b tool) int { return cmp.Compare(a.Name, b.Name) })

		for _, t := range tools {
			mark, name := p.do(tokenSuccess, "●"), p.do(tokenText, t.Name)
			if !t.Active {
				mark, name = p.do(tokenDim, "○"), p.do(tokenDim, t.Name)
			}

			right := count(t.Tokens)
			if n := r.Calls[t.Name]; n > 0 {
				right = fmt.Sprintf("%d calls  %s", n, right)
			}

			rows = append(rows, pair(mark+" "+name, p.do(tokenMuted, right), width))
		}
	}

	return rows
}

// costRows is the /cost screen: tokens, price and cost by kind.
func costRows(p paint, r report, width int) []string {
	rows := []string{heading(p, "Tokens and cost", width)}

	kinds := []struct {
		label  string
		tokens int
		rate   float64
	}{
		{"Input", r.Totals.Input, r.Rates.Input},
		{"Output", r.Totals.Output, r.Rates.Output},
		{"Cache read", r.Totals.CacheRead, r.Rates.CacheRead},
		{"Cache write", r.Totals.CacheWrite, r.Rates.CacheWrite},
	}

	for _, k := range kinds {
		right := count(k.tokens)
		if r.priced() {
			right = fmt.Sprintf("%s × $%.2f/M = $%.2f", right, k.rate, float64(k.tokens)*k.rate/perMillion)
		}

		rows = append(rows, pair(p.do(tokenMuted, k.label), p.do(tokenText, right), width))
	}

	rows = append(rows, "", pair(p.do(tokenText, "Total"), costText(p, r), width), "",
		p.do(tokenDim, fmt.Sprintf("%d assistant messages on this branch.", r.Totals.Messages)))

	if !r.priced() {
		rows = append(rows, p.do(tokenDim, "The model has no per-token price (billed by plan)."))
	}

	return rows
}

// promptRows is the /prompts screen: the system prompt, wrapped.
func promptRows(p paint, text string, width int) []string {
	var rows []string

	for line := range strings.SplitSeq(text, "\n") {
		if line == "" {
			rows = append(rows, "")

			continue
		}

		for _, wrapped := range wrap(line, width) {
			rows = append(rows, p.do(tokenText, wrapped))
		}
	}

	return rows
}

func costText(p paint, r report) string {
	if !r.priced() {
		return p.do(tokenMuted, "by plan")
	}

	return p.do(tokenAccent, fmt.Sprintf("$%.2f", r.cost()))
}
