package pigclaudeagent

import (
	"fmt"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/bridge"
)

// Window lengths in seconds: Claude Code's session window is five hours and its other windows are seven days.
const (
	sessionSeconds = 5 * 60 * 60
	weeklySeconds  = 7 * 24 * 60 * 60
)

// PublishUsage publishes the plan's usage as the quota event of docs/ref/quota.md.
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
// and each model's limits become one entry of Models, in the order Claude Code gave them.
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

// Channels on the event bus. pig-quota shows the quota; truffle-core also relays it, with the settings pages, into its
// live file.
const (
	// QuotaChannel carries one provider's quota. The contract lives in docs/ref/quota.md.
	QuotaChannel = "pig:quota"
)

// Quota is the payload of [QuotaChannel] as docs/ref/quota.md defines it, cut to the sections Claude Code gives: the
// plan, the windows and the windows of one model.
type Quota struct {
	// Provider is the provider id as PiG names it.
	Provider string `json:"provider"`
	// Plan is the plan name as Claude Code words it, such as "Max".
	Plan string `json:"plan,omitempty"`
	// UpdatedAt is when the figures were read, Unix seconds.
	UpdatedAt int64 `json:"updatedAt"`
	// Windows are the limits of all models, at least one.
	Windows []Window `json:"windows"`
	// Models are the limits of one model each.
	Models []ModelLimit `json:"models,omitempty"`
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

// ModelLimit is what Claude Code says about one model.
type ModelLimit struct {
	// Model names the model.
	Model string `json:"model"`
	// Windows holds the limits that apply to this model.
	Windows []Window `json:"windows,omitempty"`
}
