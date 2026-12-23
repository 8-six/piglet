package page

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
)

func TestAccount_ShowsMoneyLimitsAndTheLastReply(t *testing.T) {
	t.Parallel()

	p, view := testPage(t)
	p.tab = tabAccount

	contains(t, screen(p), "No account yet")

	view.ReadingAccount = true

	contains(t, screen(p), "Reading the account")

	view.ReadingAccount, view.KeyErr = false, api.ErrStatus

	contains(t, screen(p), "The account could not be read", "in a minute")

	view.KeyErr, view.CreditsErr = api.ErrDenied, api.ErrDenied

	contains(t, screen(p), "OpenRouter refused the key")

	view.Key = &api.Key{UsageDaily: 1.25, Policy: api.Policy{ZDR: map[string]bool{"anthropic": true}}}

	contains(t, screen(p), "only a management key may read it", "$1.25", "Key limit            none",
		"required for Anthropic")

	view.Credits = &api.Credits{Total: 20, Used: 7.5}
	view.Key = &api.Key{Limit: new(10.0), Remaining: new(4.0), Reset: "monthly"}
	view.Last = &api.Generation{Provider: "Beta", Cost: 0.002, Latency: 640, Responses: []api.Response{
		{Provider: "Alpha"}, {Provider: "Beta"},
	}}

	contains(t, screen(p), "$12.50 of $20.00 bought", "$4.00 of $10.00 left")

	p.at[tabAccount] = 8

	contains(t, screen(p), "Beta", "$0.0020", "0.6s to the first token", "Failed before it     Alpha")
}
