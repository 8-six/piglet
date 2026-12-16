// Package zai reads Z.ai GLM Coding Plan usage.
package zai

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Endpoint is the URL the usage is read from with a GET; the credential is sent to api.z.ai and nowhere else.z.ai.
const Endpoint = "https://api.z.ai/api/monitor/usage/quota/limit"

// Fetch requests usage with GET and never follows a redirect.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	body, err := providers.Get(ctx, client, Endpoint, providers.Bearer(token))
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}

// Provider is the ID PiG gives this provider; a quota is fetched only while the active model belongs to it.
const Provider = "zai"

// Parse reads the token windows into windows, the plan level into the plan, and the monthly count window (web searches
// and tools) into a window with its real counts as an analytic. An entry of another type is left out.
func Parse(body []byte, now time.Time) (*providers.Quota, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(body, &top)
	if err != nil {
		return nil, fmt.Errorf("decode usage response: %w", err)
	}

	data := providers.Object(top["data"])
	if data == nil {
		data = top
	}

	q := &providers.Quota{Provider: Provider, Plan: providers.Text(data["level"]), UpdatedAt: now.Unix()}

	for _, entry := range providers.List(data["limits"]) {
		obj := providers.Object(entry)

		switch providers.Text(obj["type"]) {
		case "TOKENS_LIMIT":
			if w, ok := tokenWindow(obj); ok {
				q.Windows = append(q.Windows, w)
			}
		case "TIME_LIMIT":
			addMonthly(q, obj)
		default:
		}
	}

	if len(q.Windows) == 0 {
		return nil, providers.ErrNoData
	}

	slices.SortStableFunc(q.Windows, func(a, b providers.Window) int { return cmp.Compare(a.Seconds, b.Seconds) })

	return q, nil
}

// tokenWindow reads a token window, which carries a bare percentage.
func tokenWindow(obj map[string]json.RawMessage) (providers.Window, bool) {
	used, ok := providers.Number(obj["percentage"])
	if !ok {
		return providers.Window{}, false
	}

	count, ok := providers.Number(obj["number"])
	if !ok || count < 1 {
		count = 1
	}

	var seconds int64

	unit, _ := providers.Number(obj["unit"])
	if length := unitSeconds(int(unit)); length > 0 {
		seconds = int64(count) * length
	}

	return providers.Window{
		ID: "tokens-" + strconv.FormatInt(seconds, 10), Label: providers.WindowLabel(seconds, "Tokens"),
		Used: providers.Percent(used), ResetsAt: providers.Time(obj["nextResetTime"]), Seconds: seconds,
	}, true
}

// month is the length of the tool call window.
const month = 30 * providers.Day

func addMonthly(q *providers.Quota, obj map[string]json.RawMessage) {
	limit, ok := providers.Number(obj["usage"])
	if !ok || limit <= 0 {
		return
	}

	used, _ := providers.Number(obj["currentValue"])

	q.Windows = append(q.Windows, providers.Window{
		ID: "tools-month", Label: "Web / month", Used: providers.UsedPercent(used, limit),
		ResetsAt: providers.Time(obj["nextResetTime"]), Seconds: month,
	})
	q.Analytics = append(q.Analytics, providers.Metric{
		Label: "Web / month", Value: count(used) + " of " + count(limit),
	})
}

func count(value float64) string { return strconv.FormatFloat(value, 'f', -1, 64) }

// unitSeconds is the length of one of the endpoint's units (3 hours, 4 days, 6 weeks), or 0 for an unknown one.
func unitSeconds(unit int) int64 {
	switch unit {
	case 3: //nolint:mnd // the endpoint's hour code
		return providers.Hour
	case 4: //nolint:mnd // the endpoint's day code
		return providers.Day
	case 6: //nolint:mnd // the endpoint's week code
		return providers.Week
	default:
		return 0
	}
}
