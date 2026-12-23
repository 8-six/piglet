// Package providers has what quota providers share: the schema, window math, JSON readers and a bounded GET.
package providers

import (
	"errors"
)

// Quota carries one provider's figures. Provider is required, and one of the windows, the balance, the spend and the
// other figures.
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

// HasFigures reports whether there is anything to show.
func (q *Quota) HasFigures() bool {
	return len(q.Windows) > 0 || q.Credits != nil || q.Spend != nil || len(q.Analytics) > 0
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
const Channel = "pig:quota"

// ErrNoData reports a response with no usable window; the fetcher then publishes nothing.
var ErrNoData = errors.New("usage response has no windows")
