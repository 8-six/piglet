package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"math"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-claude-agent/internal/ccproto"
)

const rateLimitHeaderPrefix = "anthropic-ratelimit-unified"

// windowAbbreviation is Claude Code's own window-name → header-abbreviation table; an unknown name stands for itself.
func windowAbbreviation(name string) string {
	switch name {
	case windowFiveHour:
		return "5h"
	case windowSevenDay:
		return "7d"
	case "seven_day_overage_included":
		return "7d_oi"
	default:
		return name
	}
}

// UsageWindow is one unified rate-limit window. Nil fields were absent.
type UsageWindow struct {
	Utilization *float64
	ResetsAt    *float64
}

// RateLimitInfo is the rate_limit_event payload (rate-limit.ts RateLimitInfo plus the utilization and
// surpassedThreshold the consume loop reads, index.ts:1569). Optional strings use "" for absent, optional numbers use
// nil, and a nil map value is an absent window.
type RateLimitInfo struct {
	Status             string
	ResetsAt           *float64
	RateLimitType      string
	OverageStatus      string
	OverageResetsAt    *float64
	Utilization        *float64
	SurpassedThreshold *float64
	// IsUsingOverage: the plan limit is hit but Extra Usage is serving (and billing) requests.
	IsUsingOverage bool
	UnifiedWindows map[string]*UsageWindow
}

// formatHeaderNumber renders a number as JavaScript's String(n) does for the magnitudes Claude Code sends (no exponent
// form).
func formatHeaderNumber(n float64) string { return strconv.FormatFloat(n, 'f', -1, 64) }

// rateLimitHeaders rebuilds the unified headers Claude Code can supply
// (rate-limit.ts rateLimitResponse; the status is always 200 there, so it is not returned). Only the headers that have
// a value are set.
func rateLimitHeaders(info RateLimitInfo) map[string]string {
	headers := map[string]string{}
	set := func(name, value string, present bool) {
		if present {
			headers[rateLimitHeaderPrefix+"-"+name] = value
		}
	}
	setNumber := func(name string, n *float64) {
		if n != nil {
			set(name, formatHeaderNumber(*n), true)
		}
	}

	set("status", info.Status, info.Status != "")
	setNumber("reset", info.ResetsAt)
	set("representative-claim", info.RateLimitType, info.RateLimitType != "")
	set("overage-status", info.OverageStatus, info.OverageStatus != "")
	setNumber("overage-reset", info.OverageResetsAt)

	for name, window := range info.UnifiedWindows {
		if window == nil {
			continue
		}

		abbreviation := windowAbbreviation(name)

		setNumber(abbreviation+"-utilization", window.Utilization)
		setNumber(abbreviation+"-reset", window.ResetsAt)
	}

	return headers
}

// resultErrorText is the failure text for an SDK result frame, or ok=false when it succeeded (index.ts
// resultErrorText). CC reports API failures (429 capacity, overload, prompt-too-long) with is_error on an otherwise
// success-shaped result; the dedicated error subtypes carry errors instead.
func resultErrorText(frame map[string]any) (text string, ok bool) {
	subtype, hasSubtype := frame["subtype"].(string)
	if subtype == subtypeOK {
		if !typed[bool](frame["is_error"]) {
			return "", false
		}

		if result := str(frame[kindResult]); result != "" {
			return result, true
		}

		return "Claude Code reported an error", true
	}

	if errs := list(frame["errors"]); len(errs) > 0 {
		parts := make([]string, len(errs))
		for i, e := range errs {
			parts[i] = fmt.Sprint(e) // errors is string[] in the SDK; JavaScript's String() differs only for other types
		}

		return strings.Join(parts, "\n"), true
	}

	if s, isString := frame[kindError].(string); isString {
		return s, true
	}

	if !hasSubtype {
		subtype = "unknown result"
	}

	return "Claude Code failed: " + subtype, true
}

// formatResetTime is the en-US rendering of JavaScript's toLocaleTimeString() in local time. resetsAt is Unix seconds
// (unit undocumented in the SDK; observed).
func formatResetTime(resetsAt float64) string {
	return time.Unix(int64(resetsAt), 0).Format("3:04:05 PM")
}

// describeRateLimitFailure names a failure as a rate limit when a rejection preceded it (index.ts
// describeRateLimitFailure). Leading with "Claude quota exceeded — rate limit" keeps both phrases in a truncated render
// and makes pi hand the rejected window to fallback instead of retrying it (issues #58, #183).
func describeRateLimitFailure(rej rateLimitRejection, failure string) string {
	kind := ""
	if rej.RateLimitType != "" {
		kind = " (" + rej.RateLimitType + ")"
	}

	resets := ""
	if rej.ResetsAt != nil && *rej.ResetsAt != 0 {
		resets = " — resets " + formatResetTime(*rej.ResetsAt)
	}

	return "Claude quota exceeded — rate limit" + kind + resets + ": " + failure
}

// reportHeldRateLimit takes the held event of the call that owns the open stream and clears it. PiG offers no
// after_provider_response (D1), so the headers go to the debug log where the TypeScript handed them to onResponse.
func (b *Bridge) reportHeldRateLimit(q *QueryContext) {
	q.mu.Lock()

	info := q.heldRateLimit
	if info == nil || q.currentPiStream == nil {
		q.mu.Unlock()

		return
	}

	q.heldRateLimit = nil
	q.mu.Unlock()

	headers, err := json.Marshal(rateLimitHeaders(*info))
	if err != nil {
		b.debugf("rate limit: headers unmarshalable: %v", err)

		return
	}

	b.debugf("rate limit: headers %s", headers)
}

// handleRateLimitEvent is the consume loop's reaction to a rate_limit_event frame (index.ts:1550-1582): hold and report
// the event, then notify the user and keep the dedupe bookkeeping.
func (b *Bridge) handleRateLimitEvent(ctx context.Context, host Host, q *QueryContext, info RateLimitInfo) {
	b.publishRateLimit(host, info)

	q.mu.Lock()
	q.heldRateLimit = &info
	q.mu.Unlock()
	b.reportHeldRateLimit(q)

	q.mu.Lock()
	notice := rateLimitNoticeLocked(q, info)
	q.mu.Unlock()

	if notice != "" && host != nil { // the TypeScript's piUI?.notify
		host.Notify(notice, "warning")
	}

	q.mu.Lock()
	client := q.activeQuery
	q.mu.Unlock()
	b.showUsage(ctx, host, client, info.UnifiedWindows)
}

// rateLimitNoticeLocked updates the dedupe bookkeeping for one event and returns the notice to show, "" for none. The
// caller holds q.mu.
func rateLimitNoticeLocked(q *QueryContext, info RateLimitInfo) string {
	switch info.Status {
	case "rejected":
		// Held so the failure Claude Code sends next can be named as a rate limit.
		q.rateLimitRejection = &rateLimitRejection{RateLimitType: info.RateLimitType, ResetsAt: info.ResetsAt}
		// The notice supersedes warnings; re-arm so the next window's warnings fire.
		q.lastRateLimitWarnStep, q.lastRateLimitWarnThreshold = nil, nil

		return rejectedNotice(info)
	case "allowed":
		// Back under the threshold (window reset): re-arm the warning dedupe.
		q.lastRateLimitWarnStep, q.lastRateLimitWarnThreshold = nil, nil
	case "allowed_warning":
		return warningNoticeLocked(q, info)
	default:
		// Other statuses carry no notice.
	}

	return ""
}

// rejectedNotice names the limit that was reached and when it resets.
func rejectedNotice(info RateLimitInfo) string {
	resetsAt := valueUnknown
	if info.ResetsAt != nil && *info.ResetsAt != 0 {
		resetsAt = formatResetTime(*info.ResetsAt)
	}

	kind := info.RateLimitType
	if kind == "" {
		kind = valueUnknown
	}

	if !info.IsUsingOverage {
		return fmt.Sprintf("Claude subscription rate limit reached (%s) — resets at %s", kind, resetsAt)
	}

	// The plan limit is hit but Extra Usage is serving (and billing) requests.
	until := ""
	if resetsAt != valueUnknown {
		until = " until " + resetsAt
	}

	return fmt.Sprintf(
		"Claude subscription rate limit reached (%s) — requests are now billed to Extra Usage%s", kind, until,
	)
}

// warningNoticeLocked returns the warning for a rising utilization, "" when it was already announced. The caller holds
// q.mu.
func warningNoticeLocked(q *QueryContext, info RateLimitInfo) string {
	// utilization is a fraction (0..1). The SDK emits one event per request, so only re-notify when the level rises
	// past a new step or the threshold changes.
	utilization := 0.0
	if info.Utilization != nil {
		utilization = *info.Utilization
	}

	percent := roundPercent(utilization)
	step := percent / warningStepPercent

	rose := q.lastRateLimitWarnStep == nil || step > *q.lastRateLimitWarnStep
	if !rose && sameFloat(info.SurpassedThreshold, q.lastRateLimitWarnThreshold) {
		return ""
	}

	q.lastRateLimitWarnStep = &step
	q.lastRateLimitWarnThreshold = info.SurpassedThreshold

	return fmt.Sprintf("Claude rate limit warning: %d%% used (%s)", percent, info.RateLimitType)
}

// Rate-limit warnings repeat only when utilization rises into a new step of this many percent.
const warningStepPercent = 5

// roundPercent turns a 0..1 fraction into whole percent as JavaScript's Math.round does.
func roundPercent(fraction float64) int {
	return int(math.Floor(fraction*percentScale + roundHalf))
}

// roundHalf is added before flooring to round half up.
const roundHalf = 0.5

// usageTimeout bounds the live CLI's answer to a /usage query.
const usageTimeout = 15 * time.Second

// showUsage puts the plan's usage in the footer status. The event's windows lack the per-model limits' names, so it
// asks the live CLI for its /usage rows and falls back to the windows when there is no client or the CLI does not
// answer. An empty usage keeps the last one shown.
func (b *Bridge) showUsage(
	ctx context.Context, host Host, client ccproto.Client, windows map[string]*UsageWindow,
) {
	_, canShow := host.(StatusSetter)

	_, canPublish := host.(UsagePublisher)
	if !canShow && !canPublish {
		return
	}

	set := func(usage string) {
		if usage != "" && canShow {
			b.mu.Lock()
			b.lastUsage = usage
			b.mu.Unlock()
			b.showStatus(host)
		}
	}
	// Each usage shown is also published, structured, as the quota event.
	fromWindows := func() {
		set(usageStatus(windows, b.deps.Now()))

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

		status := planUsageStatus(reply, b.deps.Now())
		if err != nil || status == "" {
			b.debugf("rate limit: get_usage unusable (%v), showing the event's windows", err)
			fromWindows()

			return
		}

		set(status)

		if snap, ok := UsageFromReply(reply, b.currentPlan(), b.deps.Now()); ok {
			b.publishUsage(host, snap)
		}
	})
}

// UsageStatusKey is the footer status entry that shows the plan, fast mode and usage windows.
const UsageStatusKey = "claude-usage"

// StatusSetter is a Host that can show a footer status; hosts without one skip it.
type StatusSetter interface {
	SetStatus(key, text string)
	ClearStatus(key string)
}

// showStatus renders the footer entry as "Claude Max · fast · 5h 6% ↻3h · 7d 76% ↻8h": the plan when configured or
// detected, "fast" while fast mode is on, then the last usage windows. With none of the three the entry is removed.
func (b *Bridge) showStatus(host any) {
	s, ok := host.(StatusSetter)
	if !ok {
		return
	}

	var parts []string
	if plan := b.currentPlan(); plan != "" {
		parts = append(parts, strings.ToUpper(plan[:1])+plan[1:])
	}

	if b.fastMode.Load() {
		parts = append(parts, "fast")
	}

	b.mu.Lock()
	if b.lastUsage != "" {
		parts = append(parts, b.lastUsage)
	}
	b.mu.Unlock()

	if len(parts) == 0 {
		s.ClearStatus(UsageStatusKey)

		return
	}

	s.SetStatus(UsageStatusKey, "Claude "+strings.Join(parts, " · "))
}

// usageStatus renders the unified windows as "5h 14% ↻3h · 7d 1% ↻2d", or "" when no window carries a utilization.
func usageStatus(windows map[string]*UsageWindow, now time.Time) string {
	var parts []string

	for _, name := range slices.Sorted(maps.Keys(windows)) {
		w := windows[name]
		if w == nil || w.Utilization == nil {
			continue
		}

		label := windowAbbreviation(name)

		var resetsAt time.Time
		if w.ResetsAt != nil {
			resetsAt = time.Unix(int64(*w.ResetsAt), 0)
		}

		parts = append(parts, fmt.Sprintf("%s %d%%", label, roundPercent(*w.Utilization))+resetsIn(resetsAt, now))
	}

	return strings.Join(parts, " · ")
}

// hoursPerDay is the length of a day in hours, for the largest unit a reset is shown in.
const hoursPerDay = 24

// resetsIn is " ↻3h": the time to a window's reset, floored to its largest unit as the Claude app shows it, or "" when
// the reset is unknown or past.
func resetsIn(at, now time.Time) string {
	d := at.Sub(now)
	switch {
	case at.IsZero() || d <= 0:
		return ""
	case d < time.Hour:
		return fmt.Sprintf(" ↻%dm", max(1, int(d/time.Minute)))
	case d < hoursPerDay*time.Hour:
		return fmt.Sprintf(" ↻%dh", int(d/time.Hour))
	}

	return fmt.Sprintf(" ↻%dd", int(d/(hoursPerDay*time.Hour)))
}

// usageWindow is one keyed limit of a get_usage reply; utilization is a percentage.
type usageWindow struct {
	DisplayName string    `json:"display_name"`
	Utilization float64   `json:"utilization"`
	ResetsAt    time.Time `json:"resets_at"`
}

// usageReply is the part of a get_usage reply the footer reads. It reads the keyed windows, not the labelled limits[]
// rows, which the server sometimes leaves out.
type usageReply struct {
	RateLimits *usageRateLimits `json:"rate_limits"`
}

// usageRateLimits holds the keyed windows of a get_usage reply.
type usageRateLimits struct {
	FiveHour    *usageWindow  `json:"five_hour"`
	SevenDay    *usageWindow  `json:"seven_day"`
	ModelScoped []usageWindow `json:"model_scoped"`
	CedarEmber  any           `json:"cedar_ember"`
}

// planUsageStatus renders a get_usage reply as
// "5h 6% ↻3h · 7d 76% ↻8h · Fable 99% ↻8h", plus "reset available" when the account holds an unused rate-limit reset.
// "" when the reply has no windows.
func planUsageStatus(raw json.RawMessage, now time.Time) string {
	var r usageReply
	if json.Unmarshal(raw, &r) != nil || r.RateLimits == nil {
		return ""
	}

	var parts []string

	add := func(label string, w *usageWindow) {
		if w != nil && label != "" {
			parts = append(parts, fmt.Sprintf("%s %d%%", label, int(math.Round(w.Utilization)))+resetsIn(w.ResetsAt, now))
		}
	}
	add("5h", r.RateLimits.FiveHour)
	add("7d", r.RateLimits.SevenDay)

	for i := range r.RateLimits.ModelScoped {
		add(r.RateLimits.ModelScoped[i].DisplayName, &r.RateLimits.ModelScoped[i])
	}

	if len(parts) == 0 {
		return ""
	}

	if holdsUnusedReset(r.RateLimits.CedarEmber) {
		parts = append(parts, "reset available")
	}

	return strings.Join(parts, " · ")
}

// holdsUnusedReset reports whether the usage reply's cedar_ember block (the reset grants /reset_rate_limits claims)
// holds a grant with resets left.
// shortcut: the nesting of grants in the block is unobserved (it was null on the probed account), so any resets_left
// above 0 counts; pin it once a live reply carries a grant.
func holdsUnusedReset(v any) bool {
	switch v := v.(type) {
	case map[string]any:
		if n, ok := v["resets_left"].(float64); ok && n > 0 {
			return true
		}

		for _, child := range v {
			if holdsUnusedReset(child) {
				return true
			}
		}
	case []any:
		if slices.ContainsFunc(v, holdsUnusedReset) {
			return true
		}
	default:
		// Scalars hold no grant.
	}

	return false
}

func sameFloat(a, b *float64) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

// RateLimitChannel is the PiG event-bus channel each rate_limit_event is published on, so footers and quota extensions
// can read the plan's usage. PiG gives a config-route provider no onResponse callback, so the TypeScript bridge's
// after_provider_response headers cannot be delivered (docs/compatibility.md D1); the payload carries the same headers.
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
		"headers":        rateLimitHeaders(info),
		"status":         info.Status,
		"rateLimitType":  info.RateLimitType,
		"isUsingOverage": info.IsUsingOverage,
		"windows":        windows,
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
