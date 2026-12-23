package pigopenrouter

import (
	"fmt"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/advice"
	"github.com/8-six/piglin/extensions/pig-openrouter/internal/api"
)

// quotaChannel carries one provider's quota: pig-quota shows it for /quota and piglin in its overlay.
const quotaChannel = "pig:quota"

// The quota event, as pig-quota's providers package describes it.
type (
	quota struct {
		Provider  string        `json:"provider"`
		UpdatedAt int64         `json:"updatedAt"`
		Windows   []quotaWindow `json:"windows"`
		Credits   *quotaCredits `json:"credits,omitempty"`
		Analytics []quotaMetric `json:"analytics,omitempty"`
	}
	quotaWindow struct {
		Label    string  `json:"label"`
		Used     float64 `json:"used"`
		ResetsAt int64   `json:"resetsAt,omitempty"`
	}
	quotaCredits struct {
		Has     bool   `json:"has"`
		Balance string `json:"balance"`
	}
	quotaMetric struct {
		Label string `json:"label"`
		Value string `json:"value"`
	}
)

// publish sends the account's figures on the quota channel, once for each time they were read.
func (a *app) publish(ctx sdk.Context, view *api.View) {
	if view.Key == nil {
		return
	}

	a.mu.Lock()
	known := !view.AccountAt.After(a.quota)
	a.quota = view.AccountAt
	a.mu.Unlock()

	if !known {
		_ = ctx.Events().Emit(quotaChannel, quotaOf(view)) // events are best effort; without the bus nobody shows it
	}
}

func quotaOf(view *api.View) quota {
	const percent = 100

	key := view.Key
	out := quota{Provider: providerID, UpdatedAt: view.AccountAt.Unix()}

	if key.Limit != nil && key.Remaining != nil && *key.Limit > 0 {
		out.Windows = append(out.Windows, quotaWindow{
			Label: "Key limit", Used: min(max((1 - *key.Remaining / *key.Limit)*percent, 0), percent),
		})
	}

	if b := key.Budget; b != nil && b.Limit > 0 && b.Scope != "key" {
		window := quotaWindow{
			Label: fmt.Sprintf("Budget (%s)", b.Scope), Used: min(max((1-b.Remaining/b.Limit)*percent, 0), percent),
		}
		if b.ResetsAt != nil {
			window.ResetsAt = b.ResetsAt.Unix()
		}

		out.Windows = append(out.Windows, window)
	}

	if view.Credits != nil {
		out.Credits = &quotaCredits{Has: view.Credits.Left() > 0, Balance: advice.USD(view.Credits.Left())}
	}

	for _, used := range []struct {
		label string
		usd   float64
	}{
		{"Used today", key.UsageDaily}, {"Used this week", key.UsageWeekly}, {"Used this month", key.UsageMonthly},
	} {
		out.Analytics = append(out.Analytics, quotaMetric{Label: used.label, Value: advice.USD(used.usd)})
	}

	return out
}
