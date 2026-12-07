// Package kimi reads Kimi Code subscription usage.
package kimi

import (
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Provider is the ID PiG gives this provider; a quota is fetched only while the active model belongs to it.
const Provider = "kimi-coding"

// Parse reads the weekly window and the rate-limit windows. A window with a missing limit, a bad duration or an unknown
// time unit is left out; the others stay.
func Parse(body []byte, now time.Time) (*providers.Quota, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(body, &top)
	if err != nil {
		return nil, fmt.Errorf("decode usage response: %w", err)
	}

	q := &providers.Quota{Provider: Provider, UpdatedAt: now.Unix()}

	if w, ok := weekly(providers.Object(top["usage"])); ok {
		q.Windows = append(q.Windows, w)
	}

	for _, entry := range providers.List(top["limits"]) {
		if w, ok := limit(providers.Object(entry)); ok {
			q.Windows = append(q.Windows, w)
		}
	}

	if len(q.Windows) == 0 {
		return nil, providers.ErrNoData
	}

	slices.SortStableFunc(q.Windows, func(a, b providers.Window) int { return cmp.Compare(a.Seconds, b.Seconds) })

	return q, nil
}

func weekly(obj map[string]json.RawMessage) (providers.Window, bool) {
	used, limit, ok := counts(obj)
	if !ok {
		return providers.Window{}, false
	}

	return providers.Window{
		ID: "weekly", Label: providers.WindowLabel(providers.Week, "Weekly"), Used: providers.UsedPercent(used, limit),
		ResetsAt: providers.Time(obj["resetTime"]), Seconds: providers.Week,
	}, true
}

func limit(entry map[string]json.RawMessage) (providers.Window, bool) {
	detail := providers.Object(entry["detail"])

	used, total, ok := counts(detail)
	if !ok {
		return providers.Window{}, false
	}

	window := providers.Object(entry["window"])

	duration, ok := providers.Number(window["duration"])
	if !ok || duration <= 0 {
		return providers.Window{}, false
	}

	unit := unitSeconds(providers.Text(window["timeUnit"]))
	if unit == 0 {
		return providers.Window{}, false
	}

	seconds := int64(duration) * unit

	return providers.Window{
		ID: fmt.Sprintf("limit-%d", seconds), Label: providers.WindowLabel(seconds, ""),
		Used:     providers.UsedPercent(used, total),
		ResetsAt: providers.Time(detail["resetTime"]), Seconds: seconds,
	}, true
}

// counts reads used and limit; a missing used is zero, as the endpoint omits a zero.
func counts(obj map[string]json.RawMessage) (used, limit float64, ok bool) {
	limit, ok = providers.Number(obj["limit"])
	if !ok || limit <= 0 {
		return 0, 0, false
	}

	used, _ = providers.Number(obj["used"])

	return used, limit, true
}

// unitSeconds is the length of a time unit, or 0 for one the endpoint did not document.
func unitSeconds(unit string) int64 {
	switch unit {
	case "TIME_UNIT_SECOND":
		return 1
	case "TIME_UNIT_MINUTE":
		return 60 //nolint:mnd // seconds in a minute
	case "TIME_UNIT_HOUR":
		return providers.Hour
	case "TIME_UNIT_DAY":
		return providers.Day
	default:
		return 0
	}
}
