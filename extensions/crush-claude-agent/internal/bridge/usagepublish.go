package bridge

import (
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"time"
)

// Window groups of a [UsageLimit]: the five-hour window and the weekly ones.
const (
	// GroupSession is the five-hour window.
	GroupSession = "session"
	// GroupWeekly is a seven-day window, of all models or of one.
	GroupWeekly = "weekly"
)

// UsageLimit is one plan limit: Utilization is a percentage (0-100), ResetsAt a Unix time in seconds or 0 when unknown.
// Group is [GroupSession] for the five-hour window and [GroupWeekly] for the seven-day ones. Model names the model a
// limit is scoped to and is empty for the limits of all models.
type UsageLimit struct {
	ID          string
	Label       string
	Group       string
	Model       string
	Utilization float64
	ResetsAt    int64
}

// UsageSnapshot is the plan's usage as one read of it gave it. The root package turns it into the quota event of the
// shared contract.
type UsageSnapshot struct {
	// Plan is the plan name ("Max", "Pro"), "" when unknown.
	Plan      string
	UpdatedAt int64
	Limits    []UsageLimit
}

// UsagePublisher is the optional Host surface that takes a usage snapshot. The host owns the wire format.
type UsagePublisher interface {
	PublishUsage(snapshot UsageSnapshot) error
}

// UsageFromReply builds a snapshot from a get_usage reply; ok is false when it has no windows.
func UsageFromReply(raw json.RawMessage, plan string, now time.Time) (UsageSnapshot, bool) {
	var r usageReply
	if json.Unmarshal(raw, &r) != nil || r.RateLimits == nil {
		return UsageSnapshot{}, false
	}

	s := UsageSnapshot{Plan: planLabel(plan), UpdatedAt: now.Unix()}
	add := func(limit UsageLimit, w *usageWindow) {
		if w == nil {
			return
		}

		limit.Utilization = w.Utilization
		if !w.ResetsAt.IsZero() {
			limit.ResetsAt = w.ResetsAt.Unix()
		}

		s.Limits = append(s.Limits, limit)
	}

	add(UsageLimit{ID: windowFiveHour, Label: "5h", Group: GroupSession}, r.RateLimits.FiveHour)
	add(UsageLimit{ID: windowSevenDay, Label: labelWeekly, Group: GroupWeekly}, r.RateLimits.SevenDay)

	for i := range r.RateLimits.ModelScoped {
		w := &r.RateLimits.ModelScoped[i]
		add(UsageLimit{ID: "model:" + w.DisplayName, Label: labelWeekly, Group: GroupWeekly, Model: w.DisplayName}, w)
	}

	return s, len(s.Limits) > 0
}

// UsageFromWindows builds a snapshot from a rate_limit_event's unified windows (utilization 0..1).
func UsageFromWindows(windows map[string]*UsageWindow, plan string, now time.Time) (UsageSnapshot, bool) {
	s := UsageSnapshot{Plan: planLabel(plan), UpdatedAt: now.Unix()}

	for _, name := range slices.Sorted(maps.Keys(windows)) {
		w := windows[name]
		if w == nil || w.Utilization == nil {
			continue
		}

		limit := UsageLimit{ID: name, Label: name, Group: GroupWeekly, Utilization: *w.Utilization * percentScale}
		switch name {
		case windowFiveHour:
			limit.Label, limit.Group = "5h", GroupSession
		case windowSevenDay:
			limit.Label = labelWeekly
		default:
			// Any other window keeps its own name as label and the weekly group.
		}

		if w.ResetsAt != nil {
			limit.ResetsAt = int64(*w.ResetsAt)
		}

		s.Limits = append(s.Limits, limit)
	}

	return s, len(s.Limits) > 0
}

func planLabel(plan string) string {
	if plan == "" {
		return ""
	}

	return strings.ToUpper(plan[:1]) + plan[1:]
}

// publishUsage hands a snapshot to a host that takes usage.
func (b *Bridge) publishUsage(host Host, s UsageSnapshot) {
	pub, ok := host.(UsagePublisher)
	if !ok {
		return
	}

	err := pub.PublishUsage(s)
	if err != nil {
		b.debugf("publish usage: %v", err)
	}
}
