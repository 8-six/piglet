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
func (p *Page) drawAccount(out []string, width int) []string {
	rows, page := p.accountRows(), p.bodyRows()
	from := min(p.at[tabAccount], max(len(rows)-page, 0))

	return append(out, p.scrollbar(rows[from:min(from+page, len(rows))], from, len(rows), width)...)
}

// accountRows are the warnings, the money, the limits, the policy and the last reply.
func (p *Page) accountRows() []string {
	view, width := p.View(), max(p.width-barCells, 1)

	var rows []string

	for _, warning := range append(p.routeWarnings(), p.accountWarnings()...) {
		for i, line := range rowtext.Wrap(warning, max(width-cursorCells, 1)) {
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
		return append(rows, p.noAccount(&view, width)...)
	}

	rows = append(rows, p.pairs(append([][2]string{{"Balance", balance(&view)}}, keyFacts(view.Key)...), width)...)

	if last := lastFacts(view.Last); len(last) > 0 {
		rows = append(append(rows, ""), p.pairs(last, width)...)
	}

	return rows
}

// noAccount says why nothing is known about the account.
func (p *Page) noAccount(view *api.View, width int) []string {
	switch {
	case !p.Settings.Reads():
		return p.empty("Reading is off", readOff, width)
	case view.ReadingAccount:
		return []string{p.Paint.Do(rowtext.TokenMuted, "Reading the account"+rowtext.GlyphEllipsis)}
	case errors.Is(view.KeyErr, api.ErrDenied):
		return p.empty("OpenRouter refused the key", "Connect again with /login.", width)
	case view.KeyErr != nil:
		return p.empty("The account could not be read", why(view.KeyErr), width)
	default:
		return p.empty("No account yet", "Connect OpenRouter with /login.", width)
	}
}

// pairs draws labels and values in two columns, or each value under its label in a narrow screen, and skips the empty
// values.
func (p *Page) pairs(facts [][2]string, width int) []string {
	const (
		labels     = 21
		leastValue = 20 // the narrowest column of values that stands beside the labels
	)

	column := labels
	stacked := width-labels < leastValue

	if stacked {
		column = cursorCells
	}

	var rows []string

	for _, fact := range facts {
		if fact[1] == "" {
			continue
		}

		lead := p.Paint.Do(rowtext.TokenMuted, fmt.Sprintf("%-*s", column, fact[0]))

		if stacked {
			rows, lead = append(rows, lead), strings.Repeat(" ", column)
		}

		for _, line := range rowtext.Wrap(fact[1], max(width-column, 1)) {
			rows = append(rows, lead+p.Paint.Do(rowtext.TokenText, line))
			lead = strings.Repeat(" ", column)
		}
	}

	return rows
}

func balance(view *api.View) string {
	switch {
	case view.Credits != nil:
		return fmt.Sprintf("%s of %s bought", advice.USD(view.Credits.Left()), advice.USD(view.Credits.Total))
	case errors.Is(view.CreditsErr, api.ErrDenied):
		return "only a management key may read it"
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
		{"Used so far", advice.USD(key.Usage)},
		{"Your provider keys", byok},
		{"Key", facts(key.Label, word(key.FreeTier, "free tier", ""))},
		{"Key limit", limit},
		{"Budget", budget},
		{"Free models", free},
		{"Key expires", until(key.ExpiresAt)},
		{"Zero data retention", retention(key.Policy)},
		{"Training on prompts", training(key.Policy)},
		{"Regions", strings.Join(key.Regions, ", ")},
	}
}

// training says for which models the account lets providers train on prompts.
func training(policy api.Policy) string {
	switch {
	case policy.NoPaidTraining && policy.NoFreeTraining:
		return "not allowed"
	case policy.NoPaidTraining:
		return "allowed on free models"
	case policy.NoFreeTraining:
		return "allowed on paid models"
	default:
		return "allowed"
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
