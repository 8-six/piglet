// Package codex reads Codex usage with one GET, leaving out missing or changed sections.
package codex

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

// claims are the parts of the token's payload that name the account.
type claims struct {
	Auth account `json:"https://api.openai.com/auth"` //nolint:tagliatelle // the token's claim
}

type account struct {
	ID string `json:"chatgpt_account_id"` //nolint:tagliatelle // the token's claim
}

// AccountID is the ChatGPT account the token's claims name, "" when it has none; the endpoint wants it as a header.
func AccountID(token string) string {
	parts := strings.Split(token, ".")
	if len(parts) < 2 { //nolint:mnd // header.payload.signature
		return ""
	}

	payload, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(parts[1], "="))
	if err != nil {
		return ""
	}

	var claims claims

	if json.Unmarshal(payload, &claims) != nil {
		return ""
	}

	return claims.Auth.ID
}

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

// models combines availability with the windows of additional and code review limits.
func models(top map[string]json.RawMessage, now time.Time) []providers.ModelLimit {
	byName := map[string]*providers.ModelLimit{}

	var order []string

	get := func(name string) *providers.ModelLimit {
		if m, ok := byName[name]; ok {
			return m
		}

		byName[name] = &providers.ModelLimit{Model: name}
		order = append(order, name)

		return byName[name]
	}

	var modelUsage map[string]struct {
		Available   *bool `json:"available"`
		AvailableAt int64 `json:"available_at"` //nolint:tagliatelle // the provider's field
	}

	if read(top["model_usage"], &modelUsage) {
		names := make([]string, 0, len(modelUsage))
		for name := range modelUsage {
			names = append(names, name)
		}

		slices.Sort(names)

		for _, name := range names {
			m, u := get(name), modelUsage[name]
			m.AvailableAt = u.AvailableAt

			switch {
			case u.Available == nil:
			case *u.Available:
				m.Status = statusAvailable
			default:
				m.Status = statusUnavailable
			}
		}
	}

	var review rateLimit
	if read(top["code_review_rate_limit"], &review) {
		get("Code review").Windows = review.windows(now)
	}

	for _, extra := range additional(top["additional_rate_limits"]) {
		get(extra.name).Windows = extra.limit.windows(now)
	}

	out := make([]providers.ModelLimit, 0, len(order))
	for _, name := range order {
		out = append(out, *byName[name])
	}

	return out
}

const (
	statusAvailable   = "available"
	statusUnavailable = "unavailable"
)

type namedLimit struct {
	name  string
	limit rateLimit
}

// additional reads extra limits from a list or a map by name; each entry may itself be a rate limit.
func additional(raw json.RawMessage) []namedLimit {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) == nil {
		var out []namedLimit

		for i, entry := range list {
			var e struct {
				Name      string          `json:"limit_name"`      //nolint:tagliatelle // the provider's field
				Feature   string          `json:"metered_feature"` //nolint:tagliatelle // the provider's field
				RateLimit json.RawMessage `json:"rate_limit"`      //nolint:tagliatelle // the provider's field
			}

			if !read(entry, &e) {
				continue
			}

			var limit rateLimit
			if !read(cmpRaw(e.RateLimit, entry), &limit) {
				continue
			}

			name := cmpString(e.Name, e.Feature, "Limit "+strconv.Itoa(i+1))
			out = append(out, namedLimit{name, limit})
		}

		return out
	}

	var byName map[string]rateLimit
	if json.Unmarshal(raw, &byName) != nil {
		return nil
	}

	names := make([]string, 0, len(byName))
	for name := range byName {
		names = append(names, name)
	}

	slices.Sort(names)

	out := make([]namedLimit, 0, len(names))
	for _, name := range names {
		out = append(out, namedLimit{name, byName[name]})
	}

	return out
}

func cmpRaw(first, second json.RawMessage) json.RawMessage {
	if len(first) > 0 && string(first) != "null" {
		return first
	}

	return second
}

func cmpString(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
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
