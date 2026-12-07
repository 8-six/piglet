// Package commandcode reads CommandCode credit balance and usage windows.
package commandcode

import (
	"encoding/json"
	"fmt"
	"strconv"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Provider is the provider ID CommandCode is registered under in PiG, which has no built-in provider of that name.
const Provider = "commandcode"

// Parse reads the credit balance, the five hour and weekly windows, and, when the usage summary is given, the monthly
// window. summary may be nil. The month's reset day is a setting of the account that the API does not return, so the
// monthly window has no reset time. A response with no window has no data.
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
		{"fiveHour", "5h", 5 * providers.Hour},
		{"weekly", "Weekly", providers.Week},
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
