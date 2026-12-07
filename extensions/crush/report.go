package crush

import (
	"slices"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

const (
	perMillion = 1e6 // prices are per million tokens
	percentOf  = 100
)

// report is everything the /context, /tools and /cost screens show.
type report struct {
	Model, Provider, Thinking string
	// Used is PiG's token count in context, Window the model's window; Known is false while PiG lacks the count.
	Used, Window int
	Known        bool

	Prompt prompt
	Quota  *quotaEntry
	Totals stats.Totals
	Rates  rates
	Calls  map[string]int // tool calls on the branch, by tool name
	Now    time.Time
}

// rates are the model's prices in dollars per million tokens; all zero for a model billed by plan.
type rates struct {
	Input, Output, CacheRead, CacheWrite float64
}

// priced reports whether the model has a per-token price.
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

// breakdown splits the window into categories. Only the total comes from PiG; the parts are estimates, and Messages is
// what remains of the total after them.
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
		{"Messages", max(used-fixed, 0), rowtext.TokenAccent},
		{"System tools", system, rowtext.TokenText},
		{"System prompt", prompt, rowtext.TokenSuccess},
		{"Skills", r.Prompt.skillTokens, rowtext.TokenAccent},
		{"MCP server tools", mcp, rowtext.TokenMuted},
		{"Memory files", r.Prompt.memory, rowtext.TokenMuted},
	}

	if r.Window > 0 {
		parts = append(parts, part{"Free space", max(r.Window-max(used, fixed), 0), rowtext.TokenDim})
	}

	return slices.DeleteFunc(parts, func(s part) bool { return s.Tokens == 0 })
}
