package agents

import (
	"encoding/json"
	"testing"
	"time"
)

func TestSummary(t *testing.T) {
	tests := []struct {
		name string
		data Data
		want string
	}{
		{"idle", Data{Mode: "plan"}, "mode plan"},
		{"running", Data{Mode: "plan", Runs: []Run{{Status: Running}, {Status: Done}}}, "mode plan · 1 running"},
		{"finished", Data{Mode: "default", Runs: []Run{{Status: Done}}}, "mode default · 1 run"},
		{"several", Data{Mode: "default", Runs: []Run{{Status: Done}, {Status: Failed}}}, "mode default · 2 runs"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := tt.data.Summary(); got != tt.want {
				t.Errorf("Summary = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestShownWithAModeOrARun(t *testing.T) {
	var none *Data

	if none.Shown() || (&Data{}).Shown() {
		t.Error("no report shows a section")
	}

	for name, data := range map[string]*Data{
		"default": {Mode: DefaultMode},
		"plan":    {Mode: "plan"},
		"runs":    {Mode: DefaultMode, Runs: []Run{{}}},
	} {
		if !data.Shown() {
			t.Errorf("%s shows no section", name)
		}
	}
}

func TestElapsedCountsToNowUntilTheRunEnds(t *testing.T) {
	now := time.UnixMilli(100_000)
	running := Run{Started: now.Add(-75 * time.Second).UnixMilli()}
	done := Run{Started: 1_000, Ended: 4_000}

	if got := Duration(running.Elapsed(now)); got != "1m15s" {
		t.Errorf("running = %s", got)
	}

	if got := done.Elapsed(now); got != 3*time.Second {
		t.Errorf("done = %s", got)
	}

	if got := (Run{}).Elapsed(now); got != 0 {
		t.Errorf("queued = %s", got)
	}
}

func TestActiveCountsQueuedAndRunningRuns(t *testing.T) {
	d := &Data{Runs: []Run{{Status: Queued}, {Status: Running}, {Status: Done}, {Status: Stopped}}}

	if got := d.Active(); got != 2 {
		t.Errorf("active = %d, want 2", got)
	}

	if (*Data)(nil).Active() != 0 {
		t.Error("no report, no active runs")
	}
}

func TestLookupsAndRoles(t *testing.T) {
	d := sample()

	if r, ok := d.RunByID("general-1"); !ok || r.Description != "fix tests" {
		t.Errorf("RunByID = %+v %v", r, ok)
	}

	if _, ok := d.RunByID("nope"); ok {
		t.Error("an unknown run is not found")
	}

	if m, ok := d.ModeByName("explore"); !ok || m.Role != "subagent" {
		t.Errorf("ModeByName = %+v %v", m, ok)
	}

	if got := d.Primaries(); len(got) != 1 || got[0].Name != "plan" {
		t.Errorf("Primaries = %+v", got)
	}

	for role, want := range map[string][2]bool{"primary": {true, false}, "subagent": {false, true}, "all": {true, true}} {
		m := Mode{Role: role}
		if m.Primary() != want[0] || m.Subagent() != want[1] {
			t.Errorf("%s: primary %v subagent %v", role, m.Primary(), m.Subagent())
		}
	}
}

func TestRunLiveOnlyWhileQueuedOrRunning(t *testing.T) {
	for status, want := range map[string]bool{Queued: true, Running: true, Done: false, Failed: false, Stopped: false} {
		if got := (Run{Status: status}).Live(); got != want {
			t.Errorf("%s live = %v", status, got)
		}
	}
}

func TestReportDecodesFromTheLiveFileJSON(t *testing.T) {
	var d Data

	raw := `{"mode":"plan","runs":[{"id":"r1","status":"running","started":5,"maxTurns":9}],` +
		`"modes":[{"name":"plan","role":"primary","active":true}]}`

	err := json.Unmarshal([]byte(raw), &d)
	if err != nil {
		t.Fatal(err)
	}

	if d.Mode != "plan" || d.Runs[0].MaxTurns != 9 || !d.Modes[0].Active || !d.Runs[0].Live() {
		t.Errorf("decoded %+v", d)
	}
}
