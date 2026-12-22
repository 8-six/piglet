// Package openkodo reads the plan usage of an OpenKodo API key.
package openkodo

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/8-six/truffle/extensions/pig-quota/providers"
)

// Endpoint is the URL the usage is read from with a GET; the credential is sent to api.openkodo.ai and nowhere else.
const Endpoint = "https://api.openkodo.ai/api/plugin/usage"

// Provider is the ID pig-openkodo gives OpenKodo; a quota is fetched only while the active model belongs to it.
const Provider = "openkodo"

// Fetch requests usage with GET and never follows a redirect.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	body, err := providers.Get(ctx, client, Endpoint, providers.Bearer(token))
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}

// Parse reads each figure independently and omits malformed values. The 5-hour and 7-day windows are fixed blocks of
// the plan period and the Plan window is the month's credits; [providers.ErrNoData] reports that none is present.
func Parse(body []byte, now time.Time) (*providers.Quota, error) {
	var data map[string]json.RawMessage

	err := json.Unmarshal(body, &data)
	if err != nil {
		return nil, fmt.Errorf("decode usage response: %w", err)
	}

	q := &providers.Quota{Provider: Provider, Plan: providers.Text(data["plan"]), UpdatedAt: now.Unix()}
	for _, spec := range windows(data) {
		if w, ok := spec.window(data); ok {
			q.Windows = append(q.Windows, w)
		}
	}

	if len(q.Windows) == 0 {
		return nil, providers.ErrNoData
	}

	q.Credits = credits(data)
	q.Analytics = requests(data)

	return q, nil
}

// windowSpec names the fields of one usage window: the server's own percentage, or an amount spent against a limit.
type windowSpec struct {
	id, label, percent, limit, spent, reset string
	seconds                                 int64
}

func windows(data map[string]json.RawMessage) []windowSpec {
	month := windowSpec{
		id: "plan", label: "Plan", percent: "plan_used_pct", limit: "credits_included_micros",
		reset: "period_end", seconds: monthDays * providers.Day,
	}

	// The month has no spent field: it is what is missing from the included credits.
	included, hasIncluded := providers.Number(data["credits_included_micros"])
	remaining, hasRemaining := providers.Number(data["credits_remaining_micros"])

	if hasIncluded && hasRemaining {
		data[spentOfPlan] = json.RawMessage(strconv.FormatFloat(included-remaining, 'f', -1, 64))
		month.spent = spentOfPlan
	}

	return []windowSpec{
		{
			id: "5h", label: "5 hours", percent: "window_5h_used_pct", limit: "credits_per_5h_micros",
			spent: "cost_5h_micros", reset: "resets_5h_at", seconds: blockHours * providers.Hour,
		},
		{
			id: "7d", label: "7 days", percent: "window_7d_used_pct", limit: "credits_per_week_micros",
			spent: "cost_7d_micros", reset: "resets_7d_at", seconds: providers.Week,
		},
		month,
	}
}

const (
	blockHours  = 5
	monthDays   = 30
	spentOfPlan = "plan_spent_micros"
)

func (s windowSpec) window(data map[string]json.RawMessage) (providers.Window, bool) {
	used, ok := providers.Number(data[s.percent])
	if !ok {
		limit, hasLimit := providers.Number(data[s.limit])
		spent, hasSpent := providers.Number(data[s.spent])

		if !hasLimit || !hasSpent || limit <= 0 {
			return providers.Window{}, false
		}

		used = providers.UsedPercent(spent, limit)
	}

	return providers.Window{
		ID: s.id, Label: s.label, Used: providers.Percent(used),
		ResetsAt: providers.Time(data[s.reset]), Seconds: s.seconds,
	}, true
}

// credits words the plan's remaining credit in dollars; the API counts in millionths of a dollar.
func credits(data map[string]json.RawMessage) *providers.Credits {
	remaining, ok := providers.Number(data["credits_remaining_micros"])
	if !ok {
		return nil
	}

	balance := dollars(remaining)
	if included, has := providers.Number(data["credits_included_micros"]); has && included > 0 {
		balance += " of " + dollars(included)
	}

	return &providers.Credits{Has: remaining > 0, Balance: balance}
}

func dollars(micros float64) string { return fmt.Sprintf("$%.2f", micros/microsPerDollar) }

const microsPerDollar = 1e6

// requests are the request counts behind the windows, with the limit when the server gives one.
func requests(data map[string]json.RawMessage) []providers.Metric {
	var out []providers.Metric

	for _, item := range []struct{ count, limit, label string }{
		{"requests_5h", "requests_limit_5h", "Requests, 5 hours"}, {"requests_7d", "", "Requests, 7 days"},
	} {
		count, ok := providers.Number(data[item.count])
		if !ok {
			continue
		}

		value := strconv.FormatFloat(count, 'f', -1, 64)
		if limit, has := providers.Number(data[item.limit]); has && limit > 0 {
			value += " of " + strconv.FormatFloat(limit, 'f', -1, 64)
		}

		out = append(out, providers.Metric{Label: item.label, Value: value})
	}

	return out
}
