package bridge

import (
	"context"
	"time"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccproto"
)

// usageTimeout bounds the live CLI's answer to a /usage query.
const usageTimeout = 15 * time.Second

// refreshUsage asks the live Claude Code for its /usage (get_usage) and publishes the plan's usage as the quota event.
func (b *Bridge) refreshUsage(
	ctx context.Context, host Host, client ccproto.Client, windows map[string]*UsageWindow,
) {
	if _, ok := host.(UsagePublisher); !ok {
		return
	}

	fromWindows := func() {
		if snap, ok := UsageFromWindows(windows, b.currentPlan(), b.deps.Now()); ok {
			b.publishUsage(host, snap)
		}
	}
	if client == nil {
		fromWindows()

		return
	}

	b.queries.Go(func() {
		ctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), usageTimeout)
		defer cancel()

		reply, err := client.Usage(ctx)
		if err == nil {
			if snap, ok := UsageFromReply(reply, b.currentPlan(), b.deps.Now()); ok {
				b.publishUsage(host, snap)

				return
			}
		}

		b.debugf("usage: get_usage unusable (%v), publishing the event's windows", err)
		fromWindows()
	})
}

// usageWindow is one keyed limit of a get_usage reply; utilization is a percentage.
type usageWindow struct {
	DisplayName string    `json:"display_name"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Utilization float64   `json:"utilization"`
	ResetsAt    time.Time `json:"resets_at"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

// usageReply is the part of a get_usage reply the quota reads.
type usageReply struct {
	RateLimits *usageRateLimits `json:"rate_limits"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

// usageRateLimits holds the keyed windows of a get_usage reply.
type usageRateLimits struct {
	FiveHour    *usageWindow  `json:"five_hour"`    //nolint:tagliatelle // wire format of the Claude Code CLI
	SevenDay    *usageWindow  `json:"seven_day"`    //nolint:tagliatelle // wire format of the Claude Code CLI
	ModelScoped []usageWindow `json:"model_scoped"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

func sameFloat(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

// RateLimitChannel is the PiG event-bus channel each rate_limit_event is published on, so footers and quota extensions
// can read the plan's usage.
const RateLimitChannel = "claude-bridge:rate-limit"

// Publisher is the optional Host surface for the event bus.
type Publisher interface {
	Publish(channel string, data any) error
}

// publishRateLimit sends the event's headers and fields to other extensions.
func (b *Bridge) publishRateLimit(host Host, info RateLimitInfo) {
	pub, ok := host.(Publisher)
	if !ok {
		return
	}

	windows := map[string]any{}

	for name, w := range info.UnifiedWindows {
		if w == nil {
			continue
		}

		window := map[string]any{}
		if w.Utilization != nil {
			window["utilization"] = *w.Utilization
		}

		if w.ResetsAt != nil {
			window["resetsAt"] = *w.ResetsAt
		}

		windows[name] = window
	}

	payload := map[string]any{
		"headers": rateLimitHeaders(info), "status": info.Status, "rateLimitType": info.RateLimitType,
		"isUsingOverage": info.IsUsingOverage, "windows": windows,
	}
	if info.Utilization != nil {
		payload["utilization"] = *info.Utilization
	}

	if info.ResetsAt != nil {
		payload["resetsAt"] = *info.ResetsAt
	}

	err := pub.Publish(RateLimitChannel, payload)
	if err != nil {
		b.debugf("publish %s: %v", RateLimitChannel, err)
	}
}

// parseRateLimitInfo reads a rate_limit_event's rate_limit_info.
func parseRateLimitInfo(m map[string]any) RateLimitInfo {
	num := func(v any) *float64 {
		if f, ok := v.(float64); ok {
			return &f
		}

		return nil
	}

	info := RateLimitInfo{
		Status: str(m["status"]), ResetsAt: num(m["resetsAt"]), RateLimitType: str(m["rateLimitType"]),
		OverageStatus: str(m["overageStatus"]), OverageResetsAt: num(m["overageResetsAt"]),
		Utilization: num(m["utilization"]), SurpassedThreshold: num(m["surpassedThreshold"]),
	}

	info.IsUsingOverage = typed[bool](m["isUsingOverage"])
	if windows := obj(m["unifiedWindows"]); windows != nil {
		info.UnifiedWindows = map[string]*UsageWindow{}

		for name, raw := range windows {
			if w := obj(raw); w != nil {
				info.UnifiedWindows[name] = &UsageWindow{Utilization: num(w["utilization"]), ResetsAt: num(w["resetsAt"])}
			} else {
				info.UnifiedWindows[name] = nil
			}
		}
	}

	return info
}
