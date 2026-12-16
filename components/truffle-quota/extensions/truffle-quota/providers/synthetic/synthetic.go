// Package synthetic reads Synthetic subscription quotas.
package synthetic

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

// Endpoint is the URL the usage is read from with a GET; the credential is sent to api.synthetic.new and nowhere
// else.synthetic.new.
const Endpoint = "https://api.synthetic.new/v2/quotas"

// Fetch requests usage with GET and never follows a redirect.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	body, err := providers.Get(ctx, client, Endpoint, providers.Bearer(token))
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}

// Provider is the provider ID Synthetic is registered under in PiG, which has no built-in provider of that name.
const Provider = "synthetic"

// Parse reads the credit limit (a window and the spend), the rolling five hour request limit, and the search and free
// tool call limits. Each is read on its own; one with a missing or changed field is left out.
func Parse(body []byte, now time.Time) (*providers.Quota, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(body, &top)
	if err != nil {
		return nil, fmt.Errorf("decode usage response: %w", err)
	}

	q := &providers.Quota{Provider: Provider, UpdatedAt: now.Unix()}

	addCredits(q, providers.Object(top["weeklyTokenLimit"]))
	addRolling(q, providers.Object(top["rollingFiveHourLimit"]))
	search := providers.Object(top["search"])
	addCounted(q, "search-hourly", "Search / hour", providers.Hour, providers.Object(search["hourly"]))
	addCounted(q, "free-tool-calls", "Free Tool Calls / day", providers.Day, providers.Object(top["freeToolCalls"]))

	if len(q.Windows) == 0 {
		return nil, providers.ErrNoData
	}

	return q, nil
}

// percentFull is 100 percent, what percentRemaining counts down from.
const percentFull = 100

// addCredits maps the weekly credit limit.
func addCredits(q *providers.Quota, obj map[string]json.RawMessage) {
	remaining, ok := providers.Number(obj["percentRemaining"])
	if !ok {
		return
	}

	q.Windows = append(q.Windows, providers.Window{
		ID: "weekly-credits", Label: "Credits / week", Used: providers.Percent(percentFull - remaining),
		ResetsAt: providers.Time(obj["nextRegenAt"]),
	})

	limit, limitOK := amount(obj["maxCredits"])
	left, leftOK := amount(obj["remainingCredits"])

	if limitOK && leftOK {
		used := limit - left
		q.Spend = &providers.Spend{Used: &used, Limit: &limit, Currency: currency(obj["maxCredits"]), Period: "week"}
	}

	if next, ok := providers.Number(obj["nextRegenCredits"]); ok {
		q.Analytics = append(q.Analytics, providers.Metric{
			Label: "Next regen", Value: "+" + strconv.FormatFloat(next, 'f', -1, 64) + " credits",
		})
	}
}

// fiveHours is the length of the rolling request window.
const fiveHours = 5 * providers.Hour

func addRolling(q *providers.Quota, obj map[string]json.RawMessage) {
	limit, ok := providers.Number(obj["max"])
	if !ok || limit <= 0 {
		return
	}

	left, ok := providers.Number(obj["remaining"])
	if !ok {
		return
	}

	q.Windows = append(q.Windows, providers.Window{
		ID: "rolling-five-hour", Label: "Requests / 5h", Used: providers.UsedPercent(limit-left, limit),
		ResetsAt: providers.Time(obj["nextTickAt"]), Seconds: fiveHours,
	})

	var limited bool
	if json.Unmarshal(obj["limited"], &limited) == nil && limited {
		q.Analytics = append(q.Analytics, providers.Metric{Label: "Requests / 5h", Value: "limited"})
	}
}

func addCounted(q *providers.Quota, id, label string, seconds int64, obj map[string]json.RawMessage) {
	limit, ok := providers.Number(obj["limit"])
	if !ok || limit <= 0 {
		return
	}

	used, ok := providers.Number(obj["requests"])
	if !ok {
		return
	}

	q.Windows = append(q.Windows, providers.Window{
		ID: id, Label: label, Used: providers.UsedPercent(used, limit),
		ResetsAt: providers.Time(obj["renewsAt"]), Seconds: seconds,
	})
}

// amount reads "$12.50" or 12.5.
func amount(raw json.RawMessage) (float64, bool) {
	if value, ok := providers.Number(raw); ok {
		return value, true
	}

	text := strings.NewReplacer("$", "", ",", "").Replace(providers.Text(raw))
	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)

	return value, err == nil
}

// currency is "USD" for an amount written with a dollar sign and unknown otherwise.
func currency(raw json.RawMessage) string {
	if strings.Contains(providers.Text(raw), "$") {
		return "USD"
	}

	return ""
}
