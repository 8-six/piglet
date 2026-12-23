package advice

import (
	"strings"
	"testing"
	"time"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

func TestRoutes_WarnsAboutWhatFails(t *testing.T) {
	t.Parallel()

	list := []api.Endpoint{{Provider: "Aa", Tag: "a", Uptime: new(50.0)}, {Provider: "Bb", Tag: "b"}}

	for name, tc := range map[string]struct {
		rule routing.Rule
		want string
	}{
		"fine":       {routing.Rule{}, ""},
		"none left":  {routing.Rule{Only: []string{"z"}}, "No provider passes your rules for M."},
		"one left":   {routing.Rule{Only: []string{"b"}}, "with no fallback"},
		"one, down":  {routing.Rule{Only: []string{"a"}}, "it is failing, with 50% uptime"},
		"first down": {routing.Rule{Order: []string{"a"}}, "Aa, your first choice for M, is failing"},
		"not served": {routing.Rule{Order: []string{"z"}}, "z, which you prefer, does not serve M."},
	} {
		got := strings.Join(Routes("M", &tc.rule, routing.Routes("a/m", &tc.rule, list, nil)), "\n")
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestAccount_WarnsAboutMoneyAndKey(t *testing.T) {
	t.Parallel()

	now := time.Now()
	soon, past := now.Add(50*time.Hour), now.Add(-time.Hour)

	for name, tc := range map[string]struct {
		key     *api.Key
		credits *api.Credits
		model   string
		want    string
	}{
		"nothing known": {},
		"enough":        {key: &api.Key{}, credits: &api.Credits{Total: 10}},
		"low":           {credits: &api.Credits{Total: 10, Used: 8}, want: "down to $2.00"},
		"used up":       {credits: &api.Credits{Total: 10, Used: 10}, want: "is used up"},
		"free model":    {credits: &api.Credits{}, model: "a/b:free"},
		"free left":     {key: &api.Key{Free: &api.FreeRequests{Remaining: 1}}, model: "a/b:free", want: "1 request"},
		"expires":       {key: &api.Key{ExpiresAt: &soon}, want: "expires in 2d"},
		"expired":       {key: &api.Key{ExpiresAt: &past}, want: "has expired"},
		"key limit":     {key: &api.Key{Limit: new(10.0), Remaining: new(0.5)}, want: "$0.50 left of the OpenRouter limit"},
		"budget":        {key: &api.Key{Budget: &api.Budget{Scope: "workspace", Limit: 5}}, want: "workspace budget"},
	} {
		got := strings.Join(Account(tc.key, tc.credits, 5, tc.model, now), "\n")
		if (tc.want == "") != (got == "") || !strings.Contains(got, tc.want) {
			t.Errorf("%s: %q, want %q", name, got, tc.want)
		}
	}
}

func TestFailure_ExplainsOnlyWhatTheUserCanFix(t *testing.T) {
	t.Parallel()

	for message, want := range map[string]string{
		"404 No endpoints found matching your data policy": "data policy",
		"404 No allowed providers are available":           "passes your rules",
		"402 Insufficient credits":                         "balance",
		"500 oops":                                         "",
	} {
		if got := Failure(message); (want == "") != (got == "") || !strings.Contains(got, want) {
			t.Errorf("Failure(%q) = %q", message, got)
		}
	}
}

func TestUSD(t *testing.T) {
	t.Parallel()

	if USD(1.5) != "$1.50" || USD(0.0012) != "$0.0012" || USD(-1) != "-$1.00" || USD(0) != "$0.00" {
		t.Error("an amount reads wrong")
	}
}
