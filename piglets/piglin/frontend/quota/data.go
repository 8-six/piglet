package quota

import (
	"fmt"
	"math"
	"strings"
	"time"
)

// Data is one provider's quota.
type Data struct {
	Provider string `json:"provider"`
	Plan     string `json:"plan,omitempty"`
	// UpdatedAt is when the figures were read, Unix seconds.
	UpdatedAt int64        `json:"updatedAt"`
	Windows   []Window     `json:"windows"`
	Credits   *Credits     `json:"credits,omitempty"`
	Spend     *Spend       `json:"spend,omitempty"`
	Models    []ModelLimit `json:"models,omitempty"`
	History   []Series     `json:"history,omitempty"`
	Cache     *Cache       `json:"cache,omitempty"`
	Analytics []Metric     `json:"analytics,omitempty"`
}

// Window is one rate limit: the share of it used and when it resets.
type Window struct {
	ID    string `json:"id,omitempty"`
	Label string `json:"label"`
	// Used is the percent used, 0 to 100; values outside are clamped when drawn.
	Used float64 `json:"used"`
	// ResetsAt is Unix seconds, 0 when unknown.
	ResetsAt int64 `json:"resetsAt,omitempty"`
	// Seconds is the length of the window, 0 when unknown.
	Seconds int64 `json:"seconds,omitempty"`
}

// Credits is the provider's prepaid balance. Balance is the provider's own text, with its unit.
type Credits struct {
	Has       bool   `json:"has"`
	Unlimited bool   `json:"unlimited,omitempty"`
	Balance   string `json:"balance,omitempty"`
}

// Spend is what was spent against a spending limit, in Currency; a nil figure is one the provider did not give.
type Spend struct {
	Used     *float64 `json:"used,omitempty"`
	Limit    *float64 `json:"limit,omitempty"`
	Currency string   `json:"currency,omitempty"`
	Period   string   `json:"period,omitempty"`
	Reached  bool     `json:"reached,omitempty"`
}

// ModelLimit is a provider's limits for one model.
type ModelLimit struct {
	Model       string   `json:"model"`
	Status      string   `json:"status,omitempty"`
	AvailableAt int64    `json:"availableAt,omitempty"`
	Windows     []Window `json:"windows,omitempty"`
}

// Series is a history the provider returned, oldest point first.
type Series struct {
	Label  string  `json:"label"`
	Unit   string  `json:"unit,omitempty"`
	Points []Point `json:"points"`
}

// Point is one sample of a Series; At is Unix seconds.
type Point struct {
	At    int64   `json:"at,omitempty"`
	Value float64 `json:"value"`
}

// Cache is prompt-cache figures the provider returned, in tokens.
type Cache struct {
	Read  int `json:"read,omitempty"`
	Write int `json:"write,omitempty"`
	Input int `json:"input,omitempty"`
	// HitRate is the provider's own percentage, nil when it gave none.
	HitRate *float64 `json:"hitRate,omitempty"`
}

// Metric is any other figure the provider returned, as a label and the text to show.
type Metric struct {
	Label string `json:"label"`
	Value string `json:"value"`
}

// Section names, in the order the overlay draws them.
const (
	SectionWindows   = "windows"
	SectionCredits   = "credits"
	SectionModels    = "models"
	SectionHistory   = "history"
	SectionAnalytics = "analytics"
)

// Usable reports whether d has anything to draw: a provider, and a window, a balance, a spend or another figure.
func (d *Data) Usable() bool {
	return d != nil && d.Provider != "" &&
		(len(d.Windows) > 0 || d.Credits != nil || d.Spend != nil || len(d.Analytics) > 0)
}

// Sections are the sections of d that have data, in drawing order. Cache figures join the analytics section.
func (d *Data) Sections() []string {
	if !d.Usable() {
		return nil
	}

	var out []string

	if len(d.Windows) > 0 {
		out = append(out, SectionWindows)
	}

	if d.Credits != nil || d.Spend != nil {
		out = append(out, SectionCredits)
	}

	if len(d.Models) > 0 {
		out = append(out, SectionModels)
	}

	if len(d.History) > 0 {
		out = append(out, SectionHistory)
	}

	if d.Cache != nil || len(d.Analytics) > 0 {
		out = append(out, SectionAnalytics)
	}

	return out
}

//nolint:gochecknoglobals // fixed display names
var providerNames = map[string]string{
	"openai-codex": "OpenAI Codex", "openkodo": "OpenKodo",
	"openai": "OpenAI", "anthropic": "Anthropic", "openrouter": "OpenRouter",
	"kimi-coding": "Kimi Code", "zai": "Z.ai", "xai": "xAI", "ollama-cloud": "Ollama Cloud",
	"opencode-go": "OpenCode Go", "synthetic": "Synthetic", "commandcode": "CommandCode", "claude": "Claude",
}

// Title is a provider id as a display name: "openai-codex" reads "OpenAI Codex", and an unknown id is title-cased.
func Title(id string) string {
	if name, ok := providerNames[id]; ok {
		return name
	}

	words := strings.FieldsFunc(id, func(r rune) bool { return r == '-' || r == '_' })
	for i, w := range words {
		words[i] = strings.ToUpper(w[:1]) + w[1:]
	}

	return strings.Join(words, " ")
}

// Percent is the window's used percent rounded and held to 0..100.
func (w Window) Percent() int { return int(math.Round(min(max(w.Used, 0), percentOf))) }

const percentOf = 100

// Left is the time until the window resets, never negative; ok is false when the reset time is unknown.
func (w Window) Left(now time.Time) (left time.Duration, ok bool) {
	if w.ResetsAt <= 0 {
		return 0, false
	}

	return max(0, time.Unix(w.ResetsAt, 0).Sub(now)), true
}

const day = 24 * time.Hour

// Short abbreviates a duration to its largest unit: 4d, 3h, 12m; "" under a minute.
func Short(d time.Duration) string {
	switch {
	case d >= 2*day:
		return fmt.Sprintf("%dd", int(d/day))
	case d >= time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return ""
	}
}

// Countdown is a duration to its two largest units for the overlay: 2d 4h, 4h 17m, 12m, "now" under a minute.
func Countdown(d time.Duration) string {
	switch {
	case d >= day:
		return fmt.Sprintf("%dd %dh", int(d/day), int((d % day).Hours()))
	case d >= time.Hour:
		return fmt.Sprintf("%dh %dm", int(d.Hours()), int((d % time.Hour).Minutes()))
	case d >= time.Minute:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	default:
		return "now"
	}
}

// Elapsed is how long ago at was, to the largest unit: "5m ago", "2h ago"; "just now" under a minute.
func Elapsed(at int64, now time.Time) string {
	if at <= 0 {
		return ""
	}

	short := Short(max(0, now.Sub(time.Unix(at, 0))))
	if short == "" {
		return "just now"
	}

	return short + " ago"
}
