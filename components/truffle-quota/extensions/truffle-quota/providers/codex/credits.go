package codex

import (
	"encoding/json"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

func credits(raw json.RawMessage, metrics []providers.Metric) (*providers.Credits, []providers.Metric) {
	var c struct {
		Has       bool            `json:"has_credits"` //nolint:tagliatelle // the provider's field
		Unlimited bool            `json:"unlimited"`
		Overage   bool            `json:"overage_limit_reached"` //nolint:tagliatelle // the provider's field
		Balance   json.RawMessage `json:"balance"`
		Local     []float64       `json:"approx_local_messages"` //nolint:tagliatelle // the provider's field
		Cloud     []float64       `json:"approx_cloud_messages"` //nolint:tagliatelle // the provider's field
	}

	if !read(raw, &c) {
		return nil, metrics
	}

	if c.Overage {
		metrics = append(metrics, providers.Metric{Label: "Overage", Value: "limit reached"})
	}

	metrics = appendRange(metrics, "Local messages", c.Local)
	metrics = appendRange(metrics, "Cloud messages", c.Cloud)

	return &providers.Credits{Has: c.Has, Unlimited: c.Unlimited, Balance: text(c.Balance)}, metrics
}

// appendRange adds an approximate range such as [20, 30] as "20 to 30", when the provider gave a non-zero one.
func appendRange(metrics []providers.Metric, label string, r []float64) []providers.Metric {
	if len(r) != 2 || (r[0] == 0 && r[1] == 0) {
		return metrics
	}

	return append(metrics, providers.Metric{Label: label, Value: number(r[0]) + " to " + number(r[1])})
}

func spend(raw json.RawMessage) *providers.Spend {
	var s struct {
		Reached bool            `json:"reached"`
		Limit   json.RawMessage `json:"individual_limit"` //nolint:tagliatelle // the provider's field
	}

	if !read(raw, &s) {
		return nil
	}

	out := providers.Spend{Reached: s.Reached}

	var limit float64
	if read(s.Limit, &limit) {
		out.Limit = &limit
	}

	if !out.Reached && out.Limit == nil {
		return nil
	}

	return &out
}
