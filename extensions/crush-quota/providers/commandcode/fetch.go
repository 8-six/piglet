package commandcode

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

const (
	// BillingEndpoint supplies the credit balance and rate limits.
	BillingEndpoint = "https://api.commandcode.ai/alpha/billing/credits"
	// SummaryEndpoint supplies the monthly usage summary.
	SummaryEndpoint = "https://api.commandcode.ai/alpha/usage/summary"
)

// Fetch requests the credits and, as a second GET, the usage summary; a failed summary only drops the monthly window.
// Redirects are never followed.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	header := providers.Bearer(token)

	credits, err := providers.Get(ctx, client, BillingEndpoint, header)
	if err != nil {
		return nil, fmt.Errorf("fetch credits: %w", err)
	}

	summary, _ := providers.Get(ctx, client, SummaryEndpoint, header)

	return Parse(credits, summary, time.Now())
}
