// Package providers holds what every quota provider shares: the published schema, the maths of quota windows, the
// readers of loosely typed usage JSON, the one bounded GET every fetcher makes, and the test fixtures.
package providers

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net/http"
	"strconv"
	"strings"
	"time"
)

// ErrStatus reports a response that is not a 200.
var ErrStatus = errors.New("usage request failed")

// Get requests url with GET and returns the body, at most 1 MiB of it.
func Get(ctx context.Context, client *http.Client, url string, header map[string]string) ([]byte, error) {
	if client == nil {
		client = &http.Client{}
	}

	bounded := *client
	if bounded.Timeout == 0 || bounded.Timeout > timeout {
		bounded.Timeout = timeout
	}

	bounded.CheckRedirect = func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, fmt.Errorf("build usage request: %w", err)
	}

	req.Header.Set("Accept", "application/json")

	for name, value := range header {
		req.Header.Set(name, value)
	}

	resp, err := bounded.Do(req)
	if err != nil {
		return nil, fmt.Errorf("request usage: %w", err)
	}

	defer func() { _ = resp.Body.Close() }()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("%w: status %d", ErrStatus, resp.StatusCode)
	}

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxBody))
	if err != nil {
		return nil, fmt.Errorf("read usage response: %w", err)
	}

	return body, nil
}

const (
	maxBody = 1 << 20
	timeout = 10 * time.Second
)

// Bearer is the Authorization header of token.
func Bearer(token string) map[string]string {
	return map[string]string{"Authorization": "Bearer " + token}
}

// Quota carries one provider's figures; Provider and at least one window are required, and other sections are optional.
type Quota struct {
	// Provider names the provider whose figures are published.
	Provider string `json:"provider"`
	// Plan holds the provider's plan name when supplied.
	Plan string `json:"plan,omitempty"`
	// UpdatedAt is when the figures were read, Unix seconds.
	UpdatedAt int64 `json:"updatedAt"`
	// Windows holds the provider's usage windows.
	Windows []Window `json:"windows"`
	// Credits holds the balance when supplied.
	Credits *Credits `json:"credits,omitempty"`
	// Spend holds spending against a limit when supplied.
	Spend *Spend `json:"spend,omitempty"`
	// Models holds model or feature limits when supplied.
	Models []ModelLimit `json:"models,omitempty"`
	// History holds provider-supplied usage history.
	History []Series `json:"history,omitempty"`
	// Cache holds provider-supplied cache figures.
	Cache *Cache `json:"cache,omitempty"`
	// Analytics holds other figures returned by the provider.
	Analytics []Metric `json:"analytics,omitempty"`
}

// Window is a rate limit. Used is a percent; ResetsAt is Unix seconds and Seconds its length, or 0 when unknown.
type Window struct {
	// ID identifies the window when supplied.
	ID string `json:"id,omitempty"`
	// Label names the window for display.
	Label string `json:"label"`
	// Used is the percentage of the window used.
	Used float64 `json:"used"`
	// ResetsAt is the reset time in Unix seconds, or zero when unknown.
	ResetsAt int64 `json:"resetsAt,omitempty"`
	// Seconds is the window length in seconds, or zero when unknown.
	Seconds int64 `json:"seconds,omitempty"`
}

// Credits is the provider's prepaid balance; Balance is its own text.
type Credits struct {
	// Has reports whether credits are available.
	Has bool `json:"has"`
	// Unlimited reports whether the balance is unlimited.
	Unlimited bool `json:"unlimited,omitempty"`
	// Balance preserves the provider's balance text.
	Balance string `json:"balance,omitempty"`
}

// Spend is spending against a limit; a nil figure is one the provider did not give.
type Spend struct {
	// Used is the amount spent, or nil when unknown.
	Used *float64 `json:"used,omitempty"`
	// Limit is the spending limit, or nil when unknown.
	Limit *float64 `json:"limit,omitempty"`
	// Currency names the currency when supplied.
	Currency string `json:"currency,omitempty"`
	// Period names the period when supplied.
	Period string `json:"period,omitempty"`
	// Reached reports whether the provider says the limit was reached.
	Reached bool `json:"reached,omitempty"`
}

// ModelLimit is what the provider says about one model or feature.
type ModelLimit struct {
	// Model names the model or feature.
	Model string `json:"model"`
	// Status holds the provider's availability status.
	Status string `json:"status,omitempty"`
	// AvailableAt is the availability time in Unix seconds when supplied.
	AvailableAt int64 `json:"availableAt,omitempty"`
	// Windows holds the limits that apply to this model.
	Windows []Window `json:"windows,omitempty"`
}

// Series is a history the provider returned, oldest point first.
type Series struct {
	// Label names the history for display.
	Label string `json:"label"`
	// Unit names the unit of its values when supplied.
	Unit string `json:"unit,omitempty"`
	// Points holds samples in chronological order.
	Points []Point `json:"points"`
}

// Point is one sample of a Series; At is Unix seconds.
type Point struct {
	// At is the sample time in Unix seconds when supplied.
	At int64 `json:"at,omitempty"`
	// Value is the provider's sample value.
	Value float64 `json:"value"`
}

// Cache is prompt-cache figures the provider returned, in tokens; HitRate is the provider's own percentage.
type Cache struct {
	// Read is the number of tokens read from cache.
	Read int `json:"read,omitempty"`
	// Write is the number of tokens written to cache.
	Write int `json:"write,omitempty"`
	// Input is the number of input tokens.
	Input int `json:"input,omitempty"`
	// HitRate is the provider's percentage, or nil when unknown.
	HitRate *float64 `json:"hitRate,omitempty"`
}

// Metric is any other figure the provider returned.
type Metric struct {
	// Label names the figure for display.
	Label string `json:"label"`
	// Value preserves the provider's figure as text.
	Value string `json:"value"`
}

// Channel is the event bus channel the quota is published on.
const Channel = "pig-crush:quota"

// ErrNoData reports a response with no usable window; the fetcher then publishes nothing.
var ErrNoData = errors.New("usage response has no windows")

const (
	// Hour is the length of an hour in seconds for provider windows.
	Hour int64 = 3600
	// Day is the length of a day in seconds for provider windows.
	Day = 24 * Hour
	// Week is the length of a week in seconds for provider windows.
	Week = 7 * Day
)

// WindowLabel names a window by its length, or returns fallback when the length is unknown.
func WindowLabel(seconds int64, fallback string) string {
	if seconds <= 0 {
		return fallback
	}

	hour := int64(time.Hour / time.Second)
	minute := int64(time.Minute / time.Second)
	hours := seconds / hour

	switch {
	case seconds == hoursPerDay*week*hour:
		return "Weekly"
	case hours >= twoDays && seconds%(hoursPerDay*hour) == 0:
		return fmt.Sprintf("%dd", hours/hoursPerDay)
	case seconds%hour == 0:
		return fmt.Sprintf("%dh", hours)
	case seconds%minute == 0:
		return fmt.Sprintf("%dm", seconds/minute)
	default:
		return fmt.Sprintf("%ds", seconds)
	}
}

const (
	hoursPerDay = 24
	week        = 7
	twoDays     = 48
)

// ResetAt returns the absolute reset time, or now plus the remaining seconds, or 0 when unknown.
func ResetAt(absolute, after int64, now time.Time) int64 {
	switch {
	case absolute > 0:
		return absolute
	case after > 0:
		return now.Unix() + after
	default:
		return 0
	}
}

// Percent holds a provider's percentage to 0..100.
func Percent(used float64) float64 { return min(max(used, 0), 100) } //nolint:mnd // a percentage

// UsedPercent is used as a percent of limit, or 0 when limit is not positive.
func UsedPercent(used, limit float64) float64 {
	if limit <= 0 {
		return 0
	}

	return Percent(used / limit * 100) //nolint:mnd // a percentage
}

// Object decodes raw as an object, or returns nil when it is anything else.
func Object(raw json.RawMessage) map[string]json.RawMessage {
	var obj map[string]json.RawMessage
	if json.Unmarshal(raw, &obj) != nil {
		return nil
	}

	return obj
}

// List decodes raw as an array, or returns nil when it is anything else.
func List(raw json.RawMessage) []json.RawMessage {
	var list []json.RawMessage
	if json.Unmarshal(raw, &list) != nil {
		return nil
	}

	return list
}

// Number reads a finite number, written as a JSON number or as a string such as "12.5".
func Number(raw json.RawMessage) (float64, bool) {
	if string(raw) == "null" {
		return 0, false
	}

	var value float64
	if json.Unmarshal(raw, &value) == nil {
		return value, !math.IsNaN(value) && !math.IsInf(value, 0)
	}

	var text string
	if json.Unmarshal(raw, &text) != nil {
		return 0, false
	}

	value, err := strconv.ParseFloat(strings.TrimSpace(text), 64)

	return value, err == nil && !math.IsNaN(value) && !math.IsInf(value, 0)
}

// Text reads a string, or "" for anything else.
func Text(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) != nil {
		return ""
	}

	return strings.TrimSpace(text)
}

// millisecondsFrom is the smallest Unix time in milliseconds; a smaller number is taken as seconds.
const millisecondsFrom = 1e11

// Time reads a moment as Unix seconds: a number of seconds or milliseconds, or an RFC 3339 string.
func Time(raw json.RawMessage) int64 {
	if value, ok := Number(raw); ok {
		if value <= 0 {
			return 0
		}

		if value > millisecondsFrom {
			value /= 1000
		}

		return int64(value)
	}

	parsed, err := time.Parse(time.RFC3339, Text(raw))
	if err != nil {
		return 0
	}

	return parsed.Unix()
}
