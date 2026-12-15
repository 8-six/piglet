package crushproviderclaude

import (
	"fmt"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/bridge"
)

// Window lengths in seconds: Claude Code's session window is five hours and its other windows are seven days.
const (
	sessionSeconds = 5 * 60 * 60
	weeklySeconds  = 7 * 24 * 60 * 60
)

// PublishUsage publishes the plan's usage as the quota event of docs/ref/quota.md. A snapshot with no window of all
// models
// publishes nothing, since the contract needs one.
func (h host) PublishUsage(s bridge.UsageSnapshot) error {
	q, ok := quotaOf(s)
	if !ok {
		return nil
	}

	err := h.ctx.Events().Emit(QuotaChannel, q)
	if err != nil {
		return fmt.Errorf("publish %s: %w", QuotaChannel, err)
	}

	return nil
}

// quotaOf turns a usage snapshot into the quota of the claude-bridge provider: the limits of all models become windows
// and each model's limits become one entry of Models, in the order Claude Code gave them. Everything is Claude Code's
// own figure; nothing is computed.
func quotaOf(s bridge.UsageSnapshot) (Quota, bool) {
	q := Quota{Provider: ProviderID, Plan: s.Plan, UpdatedAt: s.UpdatedAt}

	for _, limit := range s.Limits {
		w := Window{
			ID: limit.ID, Label: limit.Label, Used: limit.Utilization, ResetsAt: limit.ResetsAt,
			Seconds: windowSeconds(limit.Group),
		}

		if limit.Model == "" {
			q.Windows = append(q.Windows, w)

			continue
		}

		q.Models = appendModelWindow(q.Models, limit.Model, w)
	}

	return q, len(q.Windows) > 0
}

func appendModelWindow(models []ModelLimit, model string, w Window) []ModelLimit {
	for i := range models {
		if models[i].Model == model {
			models[i].Windows = append(models[i].Windows, w)

			return models
		}
	}

	return append(models, ModelLimit{Model: model, Windows: []Window{w}})
}

func windowSeconds(group string) int64 {
	switch group {
	case bridge.GroupSession:
		return sessionSeconds
	case bridge.GroupWeekly:
		return weeklySeconds
	default:
		return 0
	}
}
