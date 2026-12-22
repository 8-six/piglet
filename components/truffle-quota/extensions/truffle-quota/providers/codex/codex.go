// Package codex reads Codex usage with one GET, leaving out missing or changed sections.
package codex

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

const (
	// Endpoint is the URL the usage is read from with a GET; the credential is sent to chatgpt.com and nowhere else.
	Endpoint = "https://chatgpt.com/backend-api/wham/usage"
)

// ErrStatus is returned for a response that is not a success.
var ErrStatus = providers.ErrStatus

// Fetch asks the endpoint for the usage of the login that owns token, with GET only. client may be nil.
func Fetch(ctx context.Context, client *http.Client, token string) (*providers.Quota, error) {
	header := providers.Bearer(token)
	header["User-Agent"] = "pig-truffle-quota"

	if account := AccountID(token); account != "" {
		header["Chatgpt-Account-Id"] = account
	}

	body, err := providers.Get(ctx, client, Endpoint, header)
	if err != nil {
		return nil, fmt.Errorf("fetch usage: %w", err)
	}

	return Parse(body, time.Now())
}

// Provider is the ID PiG gives Codex; a quota is fetched only while the active model belongs to it.
const Provider = "openai-codex"

// ErrNoData is returned when the response has no window to show.
var ErrNoData = errors.New("usage response has no windows")

// Parse omits missing or changed sections and returns [ErrNoData] when no window remains.
func Parse(body []byte, now time.Time) (*providers.Quota, error) {
	var top map[string]json.RawMessage

	err := json.Unmarshal(body, &top)
	if err != nil {
		return nil, fmt.Errorf("decode usage response: %w", err)
	}

	q := &providers.Quota{Provider: Provider, Plan: title(text(top["plan_type"])), UpdatedAt: now.Unix()}

	var limit rateLimit
	if read(top["rate_limit"], &limit) {
		q.Windows = limit.windows(now)
		q.Analytics = append(q.Analytics, limit.metrics()...)
	}

	if len(q.Windows) == 0 {
		return nil, ErrNoData
	}

	q.Credits, q.Analytics = credits(top["credits"], q.Analytics)
	q.Spend = spend(top["spend_control"])
	q.Models = models(top, now)
	q.Analytics = append(q.Analytics, extras(top)...)

	return q, nil
}

// extras are the other figures the response carries: why a limit was reached and the resets left.
func extras(top map[string]json.RawMessage) []providers.Metric {
	var out []providers.Metric

	if reason := text(top["rate_limit_reached_type"]); reason != "" {
		out = append(out, providers.Metric{Label: "Limit reached", Value: reason})
	}

	var reset struct {
		Available int `json:"available_count"` //nolint:tagliatelle // the provider's field
	}

	if read(top["rate_limit_reset_credits"], &reset) && reset.Available > 0 {
		out = append(out, providers.Metric{Label: "Limit resets", Value: strconv.Itoa(reset.Available)})
	}

	return out
}

// read decodes raw into v, and reports false for a missing, null or mistyped value.
func read(raw json.RawMessage, v any) bool {
	if len(raw) == 0 || string(raw) == "null" {
		return false
	}

	return json.Unmarshal(raw, v) == nil
}

// text is a JSON string or number as text, "" for anything else.
func text(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return s
	}

	var n float64
	if json.Unmarshal(raw, &n) == nil {
		return number(n)
	}

	return ""
}

func title(s string) string {
	if s == "" {
		return ""
	}

	return strings.ToUpper(s[:1]) + s[1:]
}

func number(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }
