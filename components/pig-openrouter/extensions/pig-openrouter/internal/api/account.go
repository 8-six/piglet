package api

import (
	"context"
	"strings"
	"time"
)

// Key is what OpenRouter says about the key in use. Amounts are in USD.
//
//nolint:tagliatelle // OpenRouter's names
type Key struct {
	Label string `json:"label"`
	// Limit and Remaining are the key's own spending limit, nil without one.
	Limit     *float64 `json:"limit"`
	Remaining *float64 `json:"limit_remaining"`
	// Reset is how often the limit starts again: daily, weekly, monthly, or "" for never.
	Reset string `json:"limit_reset"`

	Usage        float64 `json:"usage"`
	UsageDaily   float64 `json:"usage_daily"`
	UsageWeekly  float64 `json:"usage_weekly"`
	UsageMonthly float64 `json:"usage_monthly"`
	// BYOKMonthly is what the user's own provider keys spent this month.
	BYOKMonthly float64 `json:"byok_usage_monthly"`

	FreeTier  bool       `json:"is_free_tier"`
	ExpiresAt *time.Time `json:"expires_at"`
	// Budget is the budget that runs out first, nil without one.
	Budget *Budget `json:"effective_budget"`
	// Free counts today's requests to free models.
	Free    *FreeRequests `json:"free_model_daily_requests"`
	Policy  Policy        `json:"data_policy"`
	Regions []string      `json:"allowed_data_regions"`
}

// FreeRequests are the requests to free models that a day allows, and those left today.
type FreeRequests struct {
	Limit     int `json:"limit"`
	Remaining int `json:"remaining"`
}

// Budget is a spending limit of the key, its workspace or its guardrails, in USD.
//
//nolint:tagliatelle // OpenRouter's names
type Budget struct {
	Scope     string     `json:"scope"`
	Limit     float64    `json:"limit_usd"`
	Remaining float64    `json:"remaining_usd"`
	Interval  string     `json:"reset_interval"`
	ResetsAt  *time.Time `json:"resets_at"`
}

// Policy is what the account allows providers to do with prompts.
//
//nolint:tagliatelle // OpenRouter's names
type Policy struct {
	NoFreeTraining bool `json:"free_model_training_disabled"`
	NoPaidTraining bool `json:"paid_model_training_disabled"`
	// ZDR says for each author, or "other", whether the account needs zero data retention.
	ZDR map[string]bool `json:"zdr_required"`
}

// RequiresZDR reports whether the account needs zero data retention for model.
func (p Policy) RequiresZDR(model string) bool {
	author, _, _ := strings.Cut(strings.TrimPrefix(model, "~"), "/")
	if author == "x-ai" {
		author = "xai"
	}

	if required, known := p.ZDR[author]; known {
		return required
	}

	return p.ZDR["other"]
}

// KeyInfo reads what OpenRouter says about the key in use.
func (c Client) KeyInfo(ctx context.Context) (*Key, error) {
	out := &Key{}

	err := c.get(ctx, "/key", out)
	if err != nil {
		return nil, err
	}

	return out, nil
}

// Credits is the account's prepaid balance in USD.
//
//nolint:tagliatelle // OpenRouter's names
type Credits struct {
	Total float64 `json:"total_credits"`
	Used  float64 `json:"total_usage"`
}

// Left is the balance.
func (c Credits) Left() float64 { return c.Total - c.Used }

// Credits reads the balance. It is [ErrDenied] for a key that needs an administrator's rights.
func (c Client) Credits(ctx context.Context) (*Credits, error) {
	out := &Credits{}

	err := c.get(ctx, "/credits", out)
	if err != nil {
		return nil, err
	}

	return out, nil
}
