package agents

import (
	"testing"
	"time"
)

func sample() Data {
	return Data{
		Mode: "plan",
		Modes: []Mode{
			{Name: "plan", Role: "primary", Active: true}, {Name: "explore", Role: "subagent"}, {Name: "both", Role: "all"},
		},
		Runs: []Run{
			{ID: "plan-a-1", Status: Running, Description: "look", Started: 1000},
			{ID: "plan-b-2", Status: Done, Background: true, Started: 1000, Ended: 61_000},
		},
	}
}

func TestData_CountsAndSummary(t *testing.T) {
	d := sample()

	if d.Active() != 1 || !d.Foreground() || len(d.Primaries()) != 2 {
		t.Errorf("data = %d, %v", d.Active(), d.Foreground())
	}

	if got := d.Summary(); got != "mode plan · 1 running" {
		t.Errorf("summary = %q", got)
	}

	d.Runs = d.Runs[1:]

	if got := d.Summary(); got != "mode plan · 1 run" {
		t.Errorf("finished = %q", got)
	}

	var none *Data
	if none.Active() != 0 || none.Foreground() {
		t.Error("nil data has runs")
	}
}

func TestRun_ElapsedAndModeRoles(t *testing.T) {
	now := time.UnixMilli(5000)

	for _, tt := range []struct {
		run  Run
		want time.Duration
	}{
		{Run{}, 0},
		{Run{Started: 1000}, 4 * time.Second},
		{Run{Started: 1000, Ended: 2000}, time.Second},
		{Run{Started: 9000}, 0},
	} {
		if got := tt.run.Elapsed(now); got != tt.want {
			t.Errorf("%+v = %v", tt.run, got)
		}
	}

	if !(Mode{Role: "all"}).Subagent() || (Mode{Role: "primary"}).Subagent() {
		t.Error("roles are wrong")
	}
}

func TestTexts_PluralTokensAndModel(t *testing.T) {
	if Plural(1, "run") != "1 run" || Plural(2, "run") != "2 runs" || Tokens(0) != "" || Tokens(1500) == "" {
		t.Error("counts are wrong")
	}

	for want, got := range map[string]string{
		"default": ModelName("", "off"), "opus·High": ModelName("anthropic/opus", "high"),
	} {
		if got != want {
			t.Errorf("model = %q, want %q", got, want)
		}
	}
}
