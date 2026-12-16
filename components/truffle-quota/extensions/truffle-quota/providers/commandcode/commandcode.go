// Package commandcode reads CommandCode credit balance and usage windows.
package commandcode

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

const (
	// BillingEndpoint supplies the credit balance and rate limits.
	BillingEndpoint = "https://api.commandcode.ai/alpha/billing/credits"
	// SummaryEndpoint supplies the monthly usage summary.
	SummaryEndpoint = "https://api.commandcode.ai/alpha/usage/summary"
)

// Fetch requests the credits and, as a second GET, the usage summary; a failed summary only drops the monthly window.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	header := providers.Bearer(token)

	credits, err := providers.Get(ctx, client, BillingEndpoint, header)
	if err != nil {
		return nil, fmt.Errorf("fetch credits: %w", err)
	}

	summary, _ := providers.Get(ctx, client, SummaryEndpoint, header)

	return Parse(credits, summary, time.Now())
}

// Provider is the provider ID CommandCode is registered under in PiG, which has no built-in provider of that name.
const Provider = "commandcode"

// Parse reads the credit balance, the five hour and weekly windows, and, when the usage summary is given, the monthly
// window.
func Parse(credits, summary []byte, now time.Time) (*providers.Quota, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(credits, &top)
	if err != nil {
		return nil, fmt.Errorf("decode credits response: %w", err)
	}

	q := &providers.Quota{Provider: Provider, UpdatedAt: now.Unix()}

	limits := providers.Object(top["windowLimits"])

	for _, entry := range []struct {
		key, label string
		seconds    int64
	}{
		{"fiveHour", "5h", 5 * providers.Hour}, {"weekly", "Weekly", providers.Week},
	} {
		obj := providers.Object(limits[entry.key])

		limit, ok := providers.Number(obj["cap"])
		if !ok || limit <= 0 {
			continue
		}

		used, ok := providers.Number(obj["used"])
		if !ok {
			continue
		}

		q.Windows = append(q.Windows, providers.Window{
			ID: entry.key, Label: entry.label, Used: providers.UsedPercent(used, limit),
			ResetsAt: providers.Time(obj["resetAt"]), Seconds: entry.seconds,
		})
	}

	wallet := providers.Object(top["credits"])
	monthly, ok := providers.Number(wallet["monthlyCredits"])

	if ok {
		purchased, _ := providers.Number(wallet["purchasedCredits"])
		free, _ := providers.Number(wallet["freeCredits"])
		balance := monthly + purchased + free

		q.Credits = &providers.Credits{Has: balance > 0, Balance: strconv.FormatFloat(balance, 'f', 2, 64)}
	}

	if used, ok := monthlyUsed(summary); ok && monthly+used > 0 {
		q.Windows = append(q.Windows, providers.Window{
			ID: "monthly", Label: "Monthly", Used: providers.UsedPercent(used, monthly+used),
		})
	}

	if len(q.Windows) == 0 {
		return nil, providers.ErrNoData
	}

	return q, nil
}

// monthlyUsed is the credits consumed this month, from the usage summary.
func monthlyUsed(summary []byte) (float64, bool) {
	var top map[string]json.RawMessage
	if json.Unmarshal(summary, &top) != nil {
		return 0, false
	}

	used, ok := providers.Number(top["totalMonthlyCredits"])

	return used, ok && used >= 0
}
