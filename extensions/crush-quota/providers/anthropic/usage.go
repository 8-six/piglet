// Package anthropic reads subscription usage from Anthropic.
package anthropic

import (
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Provider is the ID PiG gives this provider; a quota is fetched only while the active model belongs to it.
const Provider = "anthropic"

// ErrNoData reports a response with no usable windows.
var ErrNoData = errors.New("usage response has no windows")

// Parse reads independent usage windows from the response.
//
//nolint:gocognit,cyclop,funlen // Windows and optional spend are decoded independently.
func Parse(body []byte, now time.Time) (*providers.Quota, error) {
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
