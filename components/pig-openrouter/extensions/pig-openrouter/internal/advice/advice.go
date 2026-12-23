// Package advice says what the user should know before the next request: rules no provider passes, a provider in
// trouble, a balance that runs out.
package advice

import (
	"fmt"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

// Routes is what the user should know about the routes of the model called name under rule, the most urgent first.
func Routes(name string, rule *routing.Rule, routes []routing.Route) []string {
	if len(routes) == 0 {
		return nil
	}

	open := routing.Open(routes)

	if len(open) == 0 {
		return []string{fmt.Sprintf("No provider passes your rules for %s.", name)}
	}

	var out []string

	if missing := unserved(rule, routes); missing != "" {
		out = append(out, fmt.Sprintf("%s, which you prefer, does not serve %s.", missing, name))
	}

	switch first := &open[0]; {
	case len(open) == 1 && first.Health() != routing.Healthy:
		out = append(out, fmt.Sprintf("Only %s passes your rules for %s, and it is %s.",
			first.Provider, name, trouble(first)))
	case first.Place > 0 && first.Health() != routing.Healthy:
		out = append(out, fmt.Sprintf("%s, your first choice for %s, is %s.", first.Provider, name, trouble(first)))
	case len(open) == 1 && len(routes) > 1:
		out = append(out, fmt.Sprintf("Only %s passes your rules for %s, so there is no fallback.", first.Provider, name))
	default:
	}

	return out
}

// unserved is the preferred name that no endpoint has, when none of the preferred ones is there.
func unserved(rule *routing.Rule, routes []routing.Route) string {
	for _, r := range routes {
		if r.Place > 0 {
			return ""
		}
	}

	if len(rule.Order) == 0 {
		return ""
	}

	return rule.Order[0]
}

// trouble is how a route that is not healthy fares.
func trouble(r *routing.Route) string {
	word := "degraded"
	if r.Health() == routing.Down {
		word = "failing"
	}

	if r.Uptime == nil {
		return word
	}

	return fmt.Sprintf("%s, with %.0f%% uptime", word, *r.Uptime)
}

const (
	expiryNotice = 7 * 24 * time.Hour
	lowShare     = 0.1 // of a limit left
	lowFree      = 5   // free requests left today
)

// Account is what the user should know about the money and the key, the most urgent first. Either may be nil. A
// balance under low USD is worth a notice, and model is the one in use.
func Account(key *api.Key, credits *api.Credits, low float64, model string, now time.Time) []string {
	var out []string

	free := strings.HasSuffix(model, ":free")

	if text := balance(credits, low); text != "" && !free {
		out = append(out, text)
	}

	if key == nil {
		return out
	}

	if key.ExpiresAt != nil && key.ExpiresAt.Sub(now) < expiryNotice {
		when := "expires in " + rowtext.Until(now, key.ExpiresAt.Unix())
		if !key.ExpiresAt.After(now) {
			when = "has expired"
		}

		out = append(out, "The OpenRouter key "+when+".")
	}

	if text := limit(key); text != "" {
		out = append(out, text)
	}

	if free && key.Free != nil && key.Free.Remaining <= lowFree {
		out = append(out, rowtext.Plural(key.Free.Remaining, "request")+" to free models left today.")
	}

	return out
}

// balance is a notice about the prepaid credits, "" while enough is left.
func balance(credits *api.Credits, low float64) string {
	switch {
	case credits == nil, credits.Left() >= low && credits.Left() > 0:
		return ""
	case credits.Left() <= 0:
		return "The OpenRouter balance is used up. Add credits at openrouter.ai/credits."
	default:
		return "The OpenRouter balance is down to " + USD(credits.Left()) + "."
	}
}

// limit is a notice about the spending limit that runs out first, "" while enough is left.
func limit(key *api.Key) string {
	var (
		name        string
		total, left float64
	)

	switch {
	case key.Budget != nil:
		name, total, left = key.Budget.Scope+" budget", key.Budget.Limit, key.Budget.Remaining
	case key.Limit != nil && key.Remaining != nil:
		name, total, left = "limit of this key", *key.Limit, *key.Remaining
	default:
		return ""
	}

	switch {
	case left <= 0:
		return fmt.Sprintf("The OpenRouter %s, %s, is used up.", name, USD(total))
	case left < total*lowShare:
		return fmt.Sprintf("%s left of the OpenRouter %s.", USD(left), name)
	default:
		return ""
	}
}

// USD is an amount with cents, and with more digits when it is under a cent.
func USD(v float64) string {
	const cent = 0.01

	if v > 0 && v < cent {
		return fmt.Sprintf("$%.4f", v)
	}

	if v < 0 {
		return fmt.Sprintf("-$%.2f", -v)
	}

	return fmt.Sprintf("$%.2f", v)
}

// Failure says in plain words why OpenRouter refused a request, "" for an error that says enough itself.
func Failure(message string) string {
	text := strings.ToLower(message)

	switch {
	case strings.Contains(text, "data policy"), strings.Contains(text, "zero data retention"):
		return "No provider of this model fits your data policy. Your rules are in /openrouter and the account's at " +
			"openrouter.ai/settings/privacy."
	case strings.Contains(text, "no endpoints found"), strings.Contains(text, "no allowed providers"):
		return "No provider of this model passes your rules. /openrouter shows what leaves each one out."
	case strings.Contains(text, "insufficient credits"), strings.Contains(text, "requires more credits"):
		return "The OpenRouter balance is too low for this request. Add credits at openrouter.ai/credits."
	default:
		return ""
	}
}
