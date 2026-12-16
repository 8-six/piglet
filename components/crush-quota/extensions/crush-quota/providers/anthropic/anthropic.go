// Package anthropic reads subscription usage from Anthropic.
package anthropic

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Endpoint is the URL the usage is read from with a GET; the credential is sent to api.anthropic.com and nowhere else.
const Endpoint = "https://api.anthropic.com/api/oauth/usage"

// ErrStatus reports a non-success response.
var ErrStatus = providers.ErrStatus

// Fetch requests usage with GET and never follows a redirect.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	header := providers.Bearer(token)
	header["Anthropic-Beta"] = "oauth-2025-04-20"

	body, err := providers.Get(ctx, client, Endpoint, header)
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}

// Provider is the ID PiG gives this provider; a quota is fetched only while the active model belongs to it.
const Provider = "anthropic"

// ErrNoData reports a response with no usable windows.
var ErrNoData = errors.New("usage response has no windows")

// Parse reads independent usage windows from the response.
func Parse(body []byte, now time.Time) (*providers.Quota, error) { //nolint:gocognit,cyclop,funlen
	var top map[string]json.RawMessage

	err := json.Unmarshal(body, &top)
	if err != nil {
		return nil, fmt.Errorf("decode usage response: %w", err)
	}

	q := &providers.Quota{Provider: Provider, UpdatedAt: now.Unix()}

	for _, entry := range []struct {
		key, label string
		seconds    int64
		model      bool
	}{
		{"five_hour", "5h", 18000, false},
		{"seven_day", "Weekly", 604800, false},
		{"seven_day_sonnet", "Sonnet", 604800, true},
		{"seven_day_omelette", "Opus", 604800, true},
		{"seven_day_opus", "Opus (legacy)", 604800, true},
	} {
		var obj map[string]json.RawMessage
		if json.Unmarshal(top[entry.key], &obj) != nil {
			continue
		}

		var used *float64
		if json.Unmarshal(obj["utilization"], &used) != nil || used == nil {
			continue
		}

		var reset string

		_ = json.Unmarshal(obj["resets_at"], &reset) // malformed input keeps the zero value

		var atSeconds int64

		parsed, parseErr := time.Parse(time.RFC3339, reset)
		if parseErr == nil {
			atSeconds = parsed.Unix()
		}

		w := providers.Window{
			ID: entry.key, Label: entry.label, Used: providers.Percent(*used),
			Seconds: entry.seconds, ResetsAt: atSeconds,
		}
		if entry.model {
			q.Models = append(q.Models, providers.ModelLimit{Model: entry.label, Windows: []providers.Window{w}})
		} else {
			q.Windows = append(q.Windows, w)
		}
	}

	if len(q.Windows) == 0 {
		return nil, ErrNoData
	}

	var extra map[string]json.RawMessage
	if json.Unmarshal(top["extra_usage"], &extra) == nil {
		var used, limit *float64

		_ = json.Unmarshal(extra["used_credits"], &used)   // malformed input keeps the zero value
		_ = json.Unmarshal(extra["monthly_limit"], &limit) // malformed input keeps the zero value

		var currency string

		_ = json.Unmarshal(extra["currency"], &currency) // malformed input keeps the zero value

		if used != nil {
			v := *used / centsPerUnit
			used = &v
		}

		if limit != nil {
			v := *limit / centsPerUnit
			limit = &v
		}

		if used != nil || limit != nil {
			q.Spend = &providers.Spend{Used: used, Limit: limit, Currency: currency, Period: "month"}
		}
	}

	return q, nil
}

const centsPerUnit = 100
