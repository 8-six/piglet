package codex

import (
	"encoding/json"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

type window struct {
	UsedPercent *float64 `json:"used_percent"`         //nolint:tagliatelle // the provider's field
	Seconds     int64    `json:"limit_window_seconds"` //nolint:tagliatelle // the provider's field
	After       int64    `json:"reset_after_seconds"`  //nolint:tagliatelle // the provider's field
	At          int64    `json:"reset_at"`             //nolint:tagliatelle // the provider's field
}

type rateLimit struct {
	Allowed   *bool           `json:"allowed"`
	Reached   bool            `json:"limit_reached"`    //nolint:tagliatelle // the provider's field
	Primary   json.RawMessage `json:"primary_window"`   //nolint:tagliatelle // the provider's field
	Secondary json.RawMessage `json:"secondary_window"` //nolint:tagliatelle // the provider's field
}

func (r rateLimit) windows(now time.Time) []providers.Window {
	var out []providers.Window

	for _, w := range []struct {
		id, fallback string
		raw          json.RawMessage
	}{{"primary", "Primary", r.Primary}, {"secondary", "Secondary", r.Secondary}} {
		var value window
		if !read(w.raw, &value) || value.UsedPercent == nil {
			continue
		}

		out = append(out, providers.Window{
			ID: w.id, Label: providers.WindowLabel(value.Seconds, w.fallback), Used: providers.Percent(*value.UsedPercent),
			ResetsAt: providers.ResetAt(value.At, value.After, now), Seconds: value.Seconds,
		})
	}

	return out
}

func (r rateLimit) metrics() []providers.Metric {
	if r.Allowed != nil && !*r.Allowed {
		return []providers.Metric{{Label: "Requests", Value: "blocked"}}
	}

	if r.Reached {
		return []providers.Metric{{Label: "Requests", Value: "limit reached"}}
	}

	return nil
}
