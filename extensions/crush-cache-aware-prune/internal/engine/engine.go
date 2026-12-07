package engine

import (
	"fmt"
)

// plan is the outcome of one request.
type plan struct {
	Replace     map[int]string    // result message index to placeholder: applied prunes, and fresh ones when allowed
	Removed     map[string]int    // tokens the placeholders in Replace remove, per kind
	Fresh       map[string]string // new prunes by call ID, applied only when Verdict.Apply
	FreshKinds  map[string]string
	FreshTokens int // what the fresh prunes remove
	Tail        int // what their earliest change makes the cache rewrite
	Verdict     verdict
}

func placeholder(r reason) string {
	return fmt.Sprintf("[Output pruned to save context: %s. Run the tool again if you need it.]", r)
}

// saving is what replacing a result of tokens with text removes.
func saving(tokens int, text string) int {
	return max(0, tokens-estimate(map[string]any{"content": text}))
}

// run decides one request: re-apply the applied prunes, find new ones, ask the gate. With decide false (pruning paused
// or off) only the applied prunes are re-applied.
//
//nolint:revive // deciding is a mode of one decision, not control coupling
func run(c *conversation, s Settings, l *ledger, p profile, m moment, deciding bool) plan {
	out := plan{
		Replace: map[int]string{}, Removed: map[string]int{}, Fresh: map[string]string{}, FreshKinds: map[string]string{},
	}
	protected := s.protectedTools()

	for _, x := range c.Calls {
		text, kind, ok := l.get(x.ID)
		if !ok || x.Result < 0 || protected[x.Tool] {
			continue
		}

		out.Replace[x.Result] = text
		out.Removed[kind] += saving(x.Tokens, text)
	}

	if !deciding {
		return out
	}

	first := len(c.Messages)

	for id, r := range find(c, s) {
		if _, _, done := l.get(id); done || l.isRestored(id) {
			continue
		}

		x := c.ByID[id]
		text := placeholder(r)

		out.Fresh[id], out.FreshKinds[id] = text, r.kind()
		out.FreshTokens += saving(x.Tokens, text)
		first = min(first, x.Result)
	}

	for i := first; i < len(c.Tokens); i++ {
		out.Tail += c.Tokens[i]
	}

	out.Verdict = decide(p, m, out.FreshTokens, out.Tail, gateOptions{
		Horizon: s.Gate.Horizon, Margin: s.Gate.Margin, WarmPrunes: s.Gate.WarmPrunes,
	})

	if out.Verdict.Apply {
		for id, text := range out.Fresh {
			x := c.ByID[id]
			out.Replace[x.Result] = text
			out.Removed[out.FreshKinds[id]] += saving(x.Tokens, text)
		}
	}

	return out
}
