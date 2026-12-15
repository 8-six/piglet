package crushproviderclaude

import (
	"encoding/json"
	"reflect"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/bridge"
)

func TestQuotaFromAUsageReply(t *testing.T) {
	raw := json.RawMessage(`{"rate_limits":{"five_hour":{"utilization":6,"resets_at":"2026-12-03T21:00:00Z"},` +
		`"seven_day":{"utilization":4,"resets_at":"2026-12-10T14:00:00Z"},` +
		`"model_scoped":[{"display_name":"Opus","utilization":12,"resets_at":"2026-12-10T14:00:00Z"}]}}`)

	snapshot, ok := bridge.UsageFromReply(raw, "max", time.Unix(100, 0))
	if !ok {
		t.Fatal("no snapshot")
	}

	got, ok := quotaOf(snapshot)
	if !ok {
		t.Fatal("no quota")
	}

	weekSec := time.Date(2026, 12, 10, 14, 0, 0, 0, time.UTC).Unix()
	want := Quota{
		Provider: "claude", Plan: "Max", UpdatedAt: 100,
		Windows: []Window{
			{ID: "five_hour", Label: "5h", Used: 6, ResetsAt: time.Date(
				2026, 12, 3, 21, 0, 0, 0, time.UTC,
			).Unix(), Seconds: 18000},
			{ID: "seven_day", Label: "Weekly", Used: 4, ResetsAt: weekSec, Seconds: 604800},
		},
		Models: []ModelLimit{{Model: "Opus", Windows: []Window{
			{ID: "model:Opus", Label: "Weekly", Used: 12, ResetsAt: weekSec, Seconds: 604800},
		}}},
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("quota\n got %+v\nwant %+v", got, want)
	}
}

func TestQuotaFromTheWindowsOfARateLimitEvent(t *testing.T) {
	used, reset := 0.25, 1000.0

	snapshot, _ := bridge.UsageFromWindows(map[string]*bridge.UsageWindow{
		"five_hour": {Utilization: &used, ResetsAt: &reset},
	}, "", time.Unix(1, 0))

	got, ok := quotaOf(snapshot)
	if !ok || len(got.Windows) != 1 || got.Models != nil {
		t.Fatalf("quota = %+v, %t", got, ok)
	}

	if w := got.Windows[0]; w.Label != "5h" || w.Used != 25 || w.ResetsAt != 1000 || w.Seconds != 18000 {
		t.Errorf("window = %+v", w)
	}
}

// docs/ref/quota.md requires one window; a snapshot of model limits only is not published.
func TestQuotaNeedsAWindowOfAllModels(t *testing.T) {
	_, ok := quotaOf(
		bridge.UsageSnapshot{Limits: []bridge.UsageLimit{{ID: "model:Opus", Model: "Opus", Group: bridge.GroupWeekly}}},
	)
	if ok {
		t.Error("a snapshot with only a model's window was published")
	}
}

func TestQuotaGroupsAModelsWindowsTogetherInOrder(t *testing.T) {
	got, ok := quotaOf(bridge.UsageSnapshot{Limits: []bridge.UsageLimit{
		{Label: "Weekly", Group: bridge.GroupWeekly},
		{ID: "a1", Model: "A", Group: bridge.GroupWeekly},
		{ID: "b1", Model: "B", Group: bridge.GroupWeekly},
		{ID: "a2", Model: "A", Group: bridge.GroupSession},
	}})
	if !ok || len(got.Models) != 2 || got.Models[0].Model != "A" || len(got.Models[0].Windows) != 2 {
		t.Fatalf("models = %+v", got.Models)
	}

	if got.Models[1].Model != "B" || got.Models[0].Windows[1].Seconds != 18000 {
		t.Errorf("models = %+v", got.Models)
	}
}

func TestWindowSecondsOfAnUnknownGroupIsUnknown(t *testing.T) {
	if windowSeconds("other") != 0 || windowSeconds("") != 0 {
		t.Error("an unknown group got a length")
	}
}
