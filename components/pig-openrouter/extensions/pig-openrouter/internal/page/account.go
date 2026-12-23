package page

import (
	"errors"
	"fmt"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/advice"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
)

// drawAccount draws the account from the row the user scrolled to.
func (p *Page) drawAccount(out []string) []string {
	rows := p.accountRows()
	from := min(p.at[tabAccount], len(rows))

	return append(out, rows[from:min(from+p.page()+headRows, len(rows))]...)
}

// accountRows are the warnings, the money, the limits, the policy and the last reply.
func (p *Page) accountRows() []string {
	view := p.View()

	var rows []string

	for _, warning := range p.warnings() {
		for i, line := range rowtext.Wrap(warning, max(p.width-cursorCells, 1)) {
			lead := strings.Repeat(" ", cursorCells)
			if i == 0 {
				lead = icon.Warning.Lead()
			}

			rows = append(rows, p.Paint.Do(rowtext.TokenWarning, lead+line))
		}
	}

	if len(rows) > 0 {
		rows = append(rows, "")
	}

	if view.Key == nil && view.Credits == nil {
		head, hint := "No account yet", "Connect OpenRouter with /login, then use one of its models."
		if errors.Is(view.CreditsErr, api.ErrDenied) {
			head, hint = "OpenRouter refused the key", "Connect again with /login."
		}

		rows = append(rows, p.Paint.Strong(rowtext.TokenText, head))
		for _, line := range rowtext.Wrap(hint, max(p.width, 1)) {
			rows = append(rows, p.Paint.Do(rowtext.TokenMuted, line))
		}

		return rows
	}

	rows = append(rows, p.pairs(append([][2]string{{"Balance", balance(&view)}}, keyFacts(view.Key)...))...)

	if last := lastFacts(view.Last); len(last) > 0 {
		rows = append(append(rows, ""), p.pairs(last)...)
	}

	return rows
}

// pairs draws labels and values in two columns and skips the empty values.
func (p *Page) pairs(facts [][2]string) []string {
	const labels = 20

	var rows []string

	for _, fact := range facts {
		if fact[1] != "" {
			rows = append(rows, p.Paint.Do(rowtext.TokenMuted, fmt.Sprintf("%-*s", labels, fact[0]))+
				p.Paint.Do(rowtext.TokenText, rowtext.Cut(fact[1], max(p.width-labels, 1))))
		}
	}

	return rows
}

func balance(view *api.View) string {
	switch {
	case view.Credits != nil:
		return fmt.Sprintf("%s of %s bought", advice.USD(view.Credits.Left()), advice.USD(view.Credits.Total))
	case errors.Is(view.CreditsErr, api.ErrDenied):
		return "this key may not read it; a management key may"
	case view.CreditsErr != nil:
		return "could not be read"
	default:
		return "reading" + rowtext.GlyphEllipsis
	}
}

func keyFacts(key *api.Key) [][2]string {
	if key == nil {
		return nil
	}

	limit := "none"
	if key.Limit != nil && key.Remaining != nil {
		limit = facts(advice.USD(*key.Remaining)+" of "+advice.USD(*key.Limit)+" left", key.Reset)
	}

	budget, free, byok := "", "", ""

	if b := key.Budget; b != nil && b.Limit > 0 {
		budget = facts(fmt.Sprintf("%s of %s left", advice.USD(b.Remaining), advice.USD(b.Limit)), b.Scope, b.Interval)
		if b.ResetsAt != nil {
			budget = facts(budget, "resets "+until(b.ResetsAt))
		}
	}

	if key.Free != nil {
		free = fmt.Sprintf("%d of %d left today", key.Free.Remaining, key.Free.Limit)
	}

	if key.BYOKMonthly > 0 {
		byok = advice.USD(key.BYOKMonthly) + " this month"
	}

	return [][2]string{
		{"Used today", advice.USD(key.UsageDaily)},
		{"Used this week", advice.USD(key.UsageWeekly)},
		{"Used this month", advice.USD(key.UsageMonthly)},
		{"Used in all", advice.USD(key.Usage)},
		{"Your provider keys", byok},
		{"Key", facts(key.Label, word(key.FreeTier, "free tier", ""))},
		{"Key limit", limit},
		{"Budget", budget},
		{"Free models", free},
		{"Key expires", until(key.ExpiresAt)},
		{"Zero retention", retention(key.Policy)},
		{"Training", word(key.Policy.NoPaidTraining, "not allowed", "allowed") + " on paid models, " +
			word(key.Policy.NoFreeTraining, "not allowed", "allowed") + " on free ones"},
		{"Regions", strings.Join(key.Regions, ", ")},
	}
}

// retention says for which authors the account needs zero data retention.
func retention(policy api.Policy) string {
	names := map[string]string{"anthropic": "Anthropic", "google": "Google", "openai": "OpenAI", "xai": "xAI"}

	var out []string

	for _, author := range []string{"anthropic", "google", "openai", "xai", "other"} {
		if !policy.ZDR[author] {
			continue
		}

		if name, known := names[author]; known {
			out = append(out, name)
		} else {
			out = append(out, "other models")
		}
	}

	switch len(out) {
	case 0:
		return "not required by the account"
	case len(names) + 1:
		return "required for every model"
	default:
		return "required for " + strings.Join(out, ", ")
	}
}

func lastFacts(last *api.Generation) [][2]string {
	if last == nil {
		return nil
	}

	latency := ""
	if last.Latency > 0 {
		latency = fmt.Sprintf("%.1fs to the first token", last.Latency/millis)
	}

	var failed []string

	for _, r := range last.Responses {
		if r.Provider != last.Provider {
			failed = append(failed, r.Provider)
		}
	}

	return [][2]string{
		{"Last reply", facts(last.Provider, advice.USD(last.Cost), latency, word(last.BYOK, "your key", ""))},
		{"Failed before it", strings.Join(failed, ", ")},
	}
}
