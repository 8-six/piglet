// Package openrouter reads the quota of an OpenRouter API key.
package openrouter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-quota/providers"
)

// Endpoint is the URL the usage is read from with a GET; the credential is sent to openrouter.ai and nowhere else.
const Endpoint = "https://openrouter.ai/api/v1/key"

// ErrStatus reports a non-success response.
var ErrStatus = providers.ErrStatus

// Fetch requests usage with GET and never follows a redirect.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	header := providers.Bearer(token)

	body, err := providers.Get(ctx, client, Endpoint, header)
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}

// Provider is the ID PiG gives OpenRouter; a quota is fetched only while the active model belongs to it.
const Provider = "openrouter"

// ErrNoData reports that the response has no usable limit and usage pair.
var ErrNoData = errors.New("usage response has no windows")

// Parse reads each figure independently and omits malformed values.
func Parse(body []byte, now time.Time) (*providers.Quota, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(body, &top)
	if err != nil {
		return nil, fmt.Errorf("decode usage response: %w", err)
	}

	var data map[string]json.RawMessage
	if json.Unmarshal(top["data"], &data) != nil {
		return nil, ErrNoData
	}

	limit, hasLimit := number(data["limit"])

	used, hasUsed := number(data["usage"])
	if !hasLimit || limit <= 0 || !hasUsed || used < 0 {
		return nil, ErrNoData
	}

	q := &providers.Quota{
		Provider: Provider, UpdatedAt: now.Unix(),
		Windows: []providers.Window{{Label: "Key limit", Used: providers.Percent(used / limit * percentScale)}},
		Spend:   &providers.Spend{Used: &used, Limit: &limit, Currency: "USD"},
	}

	for _, item := range []struct{ field, label string }{
		{"usage_daily", "Daily usage"}, {"usage_weekly", "Weekly usage"}, {"usage_monthly", "Monthly usage"},
	} {
		if value, ok := number(data[item.field]); ok && value >= 0 {
			text := "$" + strconv.FormatFloat(value, 'f', -1, 64)
			q.Analytics = append(q.Analytics, providers.Metric{Label: item.label, Value: text})
		}
	}

	return q, nil
}

const percentScale = 100

func number(raw json.RawMessage) (float64, bool) {
	var value *float64
	if json.Unmarshal(raw, &value) != nil || value == nil {
		return 0, false
	}

	return *value, true
}
