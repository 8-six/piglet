package codex

import (
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"github.com/8-six/truffle/extensions/truffle-quota/providers"
)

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
