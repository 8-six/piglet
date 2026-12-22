package bridge

import (
	"math"
	"testing"
	"time"
)

func TestUpdateUsage_MergesAndPrices(t *testing.T) {
	out := map[string]any{}
	model := map[string]any{"cost": map[string]any{"input": 1.0, "output": 2.0, "cacheRead": 3.0, "cacheWrite": 4.0}}

	updateUsage(out, parseSdkUsage(map[string]any{
		"input_tokens": 1e6, "cache_read_input_tokens": 3e6, "cache_creation_input_tokens": 1e6,
	}), model)
	report := updateUsage(out, parseSdkUsage(map[string]any{
		"output_tokens": 1e6, "output_tokens_details": map[string]any{"thinking_tokens": 7.0},
	}), model)

	usage := obj(out["usage"])
	total, _ := number(obj(usage["cost"])["total"])

	if usage["totalTokens"] != 6_000_000 || usage["reasoning"] != 7 || math.Abs(total-16) > 1e-9 {
		t.Errorf("usage = %v", usage)
	}

	if report.CachePct != 60 || report.Reasoning == nil {
		t.Errorf("report = %+v", report)
	}
}

func TestUsageFromReply_ListsTheWindows(t *testing.T) {
	now := time.Unix(100, 0)

	got, ok := UsageFromReply([]byte(`{"rate_limits":{"five_hour":{"utilization":12,"resets_at":"1970-01-02T00:00:00Z"},
		"seven_day":{"utilization":3},"model_scoped":[{"display_name":"Opus","utilization":4}]}}`), "max", now)
	if !ok || got.Plan != "Max" || got.UpdatedAt != 100 || len(got.Limits) != 3 {
		t.Fatalf("snapshot = %+v, %v", got, ok)
	}

	if l := got.Limits[0]; l.Label != "5h" || l.Group != GroupSession || l.ResetsAt != 86400 || l.Utilization != 12 {
		t.Errorf("five hour = %+v", l)
	}

	if got.Limits[2].Model != "Opus" || got.Limits[2].Group != GroupWeekly {
		t.Errorf("scoped = %+v", got.Limits[2])
	}
}

func TestUsageFromReply_NothingWithoutLimits(t *testing.T) {
	for _, raw := range []string{"", "{}", `{"rate_limits":{}}`} {
		if _, ok := UsageFromReply([]byte(raw), "", time.Unix(100, 0)); ok {
			t.Errorf("%q gave a snapshot", raw)
		}
	}
}

func TestUsageFromWindows_ScalesFractions(t *testing.T) {
	u, reset := 0.25, 50.0

	got, ok := UsageFromWindows(map[string]*UsageWindow{
		"seven_day": {Utilization: &u}, "five_hour": {Utilization: &u, ResetsAt: &reset}, "empty": {}, "nil": nil,
	}, "", time.Unix(0, 0))
	if !ok || len(got.Limits) != 2 || got.Limits[0].ID != "five_hour" || got.Limits[0].Utilization != 25 {
		t.Errorf("snapshot = %+v", got)
	}

	if got.Limits[0].ResetsAt != 50 || got.Limits[1].Label != "Weekly" {
		t.Errorf("limits = %+v", got.Limits)
	}
}
