package bridge

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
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
// surpassedThreshold the consume loop reads, index.ts:1569).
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

// rateLimitHeaders rebuilds the unified headers Claude Code can supply (rate-limit.ts rateLimitResponse; the status is
// always 200 there, so it is not returned).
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
// resultErrorText).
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

// formatResetTime is the en-US rendering of JavaScript's toLocaleTimeString() in local time.
func formatResetTime(resetsAt float64) string {
	return time.Unix(int64(resetsAt), 0).Format("3:04:05 PM")
}

// describeRateLimitFailure names a failure as a rate limit when a rejection preceded it (index.ts
// describeRateLimitFailure).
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

// reportHeldRateLimit takes the held event of the call that owns the open stream and clears it.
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
	b.refreshUsage(ctx, host, client, info.UnifiedWindows)
}

// rateLimitNoticeLocked updates the dedupe bookkeeping for one event and returns the notice to show, "" for none.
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

// warningNoticeLocked returns the warning for a rising utilization, "" when it was already announced.
func warningNoticeLocked(q *QueryContext, info RateLimitInfo) string {
	// utilization is a fraction (0..1).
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
