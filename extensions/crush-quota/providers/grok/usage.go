// Package grok reads Grok subscription credits from the Grok CLI billing endpoint.
package grok

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Provider is the ID PiG gives xAI; a quota is fetched only while the active model belongs to it.
const Provider = "xai"

// Parse reads the current credit period as one window, each product's usage as a model limit with the same period, and
// the on-demand cap as spend. A response without a period of positive length has no data. The endpoint omits a zero, so
// a period with no creditUsagePercent is zero percent used.
func Parse(body []byte, now time.Time) (*providers.Quota, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(body, &top)
	if err != nil {
		return nil, fmt.Errorf("decode usage response: %w", err)
	}

	config := providers.Object(top["config"])
	period := providers.Object(config["currentPeriod"])

	start := providers.Time(first(period["start"], config["billingPeriodStart"]))
	end := providers.Time(first(period["end"], config["billingPeriodEnd"]))

	if start <= 0 || end <= start {
		return nil, providers.ErrNoData
	}

	label := "Month"
	if providers.Text(period["type"]) == "USAGE_PERIOD_TYPE_WEEKLY" || unified(config["isUnifiedBillingUser"]) {
		label = "Week"
	}

	credits, _ := providers.Number(config["creditUsagePercent"])
	window := func(name string, used float64) providers.Window {
		return providers.Window{
			ID: strings.ToLower(name), Label: name, Used: providers.Percent(used), ResetsAt: end, Seconds: end - start,
		}
	}

	q := &providers.Quota{
		Provider: Provider, UpdatedAt: now.Unix(), Windows: []providers.Window{window(label+" (credits)", credits)},
	}

	for i, entry := range providers.List(config["productUsage"]) {
		obj := providers.Object(entry)

		used, ok := providers.Number(obj["usagePercent"])
		name := strings.TrimSpace(strings.TrimPrefix(providers.Text(obj["product"]), "Grok"))

		if i >= maxProducts || !ok || name == "" {
			continue
		}

		q.Models = append(q.Models, providers.ModelLimit{Model: name, Windows: []providers.Window{window(label, used)}})
	}

	q.Spend = onDemand(config)

	return q, nil
}

// maxProducts bounds the per-product limits taken from one response.
const maxProducts = 8

// onDemand reads the cap and what is used of it; the amounts are the provider's own units and carry no currency.
func onDemand(config map[string]json.RawMessage) *providers.Spend {
	limit, ok := providers.Number(providers.Object(config["onDemandCap"])["val"])
	if !ok || limit <= 0 {
		return nil
	}

	used, _ := providers.Number(providers.Object(config["onDemandUsed"])["val"])

	return &providers.Spend{Used: &used, Limit: &limit, Reached: used >= limit}
}

func unified(raw json.RawMessage) bool {
	var on bool

	return json.Unmarshal(raw, &on) == nil && on
}

func first(values ...json.RawMessage) json.RawMessage {
	for _, value := range values {
		if len(value) > 0 && string(value) != "null" {
			return value
		}
	}

	return nil
}
