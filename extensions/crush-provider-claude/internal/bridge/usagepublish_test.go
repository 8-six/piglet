package bridge

import (
	"encoding/json"
	"errors"
	"testing"
	"time"
)

func TestUsageFromReply(t *testing.T) {
	raw := json.RawMessage(`{"rate_limits":{"five_hour":{"utilization":6,"resets_at":"2026-12-03T21:00:00Z"},` +
		`"seven_day":{"utilization":4,"resets_at":"2026-12-10T14:00:00Z"},"model_scoped":[{"display_name":"Opus",` +
		`"utilization":12}]}}`)

	s, ok := UsageFromReply(raw, "max", time.Unix(100, 0))
	if !ok {
		t.Fatal("no snapshot")
	}

	if s.Plan != "Max" || s.UpdatedAt != 100 {
		t.Errorf("snapshot header %+v", s)
	}

	want := []UsageLimit{
		{ID: "five_hour", Label: "5h", Group: GroupSession, Utilization: 6, ResetsAt: time.Date(
			2026, 12, 3, 21, 0, 0, 0, time.UTC,
		).Unix()},
		{ID: "seven_day", Label: "Weekly", Group: GroupWeekly, Utilization: 4, ResetsAt: time.Date(
			2026, 12, 10, 14, 0, 0, 0, time.UTC,
		).Unix()},
		{ID: "model:Opus", Label: "Weekly", Group: GroupWeekly, Model: "Opus", Utilization: 12},
	}

	if len(s.Limits) != len(want) {
		t.Fatalf("limits %+v", s.Limits)
	}

	for i := range want {
		if s.Limits[i] != want[i] {
			t.Errorf("limit %d = %+v, want %+v", i, s.Limits[i], want[i])
		}
	}
}

func TestUsageFromWindows(t *testing.T) {
	u, r := 0.25, 1000.0

	s, ok := UsageFromWindows(
		map[string]*UsageWindow{"five_hour": {Utilization: &u, ResetsAt: &r}, "seven_day": nil}, "", time.Unix(1, 0),
	)
	if !ok || len(s.Limits) != 1 {
		t.Fatalf("snapshot %+v", s)
	}

	if l := s.Limits[0]; l.Utilization != 25 || l.Group != GroupSession || l.Label != "5h" || l.ResetsAt != 1000 {
		t.Errorf("limit %+v", l)
	}
}

func TestUsageFromWindowsKeepsAnUnnamedWindowAsAWeeklyOne(t *testing.T) {
	u := 0.5

	s, _ := UsageFromWindows(map[string]*UsageWindow{"seven_day_opus": {Utilization: &u}}, "pro", time.Unix(1, 0))
	if len(s.Limits) != 1 || s.Limits[0].Label != "seven_day_opus" || s.Limits[0].Group != GroupWeekly || s.Plan != "Pro" {
		t.Errorf("snapshot %+v", s)
	}
}

func TestUsageFromReplyEmpty(t *testing.T) {
	for _, raw := range []string{`{}`, `not json`, `{"rate_limits":{}}`} {
		if _, ok := UsageFromReply(json.RawMessage(raw), "", time.Now()); ok {
			t.Errorf("%s gave a snapshot", raw)
		}
	}
}

type usageHost struct {
	fakeHostForPublish

	got []UsageSnapshot
	err error
}

func (h *usageHost) PublishUsage(s UsageSnapshot) error {
	h.got = append(h.got, s)

	return h.err
}

func TestPublishUsageHandsTheSnapshotToAHostThatTakesIt(t *testing.T) {
	b := New(Deps{})
	h := &usageHost{}
	snapshot := UsageSnapshot{Plan: "Max", UpdatedAt: 5, Limits: []UsageLimit{{ID: "five_hour"}}}

	b.publishUsage(h, snapshot)

	if len(h.got) != 1 || h.got[0].Plan != "Max" || h.got[0].Limits[0].ID != "five_hour" {
		t.Errorf("published %+v", h.got)
	}

	// A host without a usage surface, and one whose publish fails, must not fail the turn.
	b.publishUsage(fakeHostForPublish{}, snapshot)
	//nolint:err113 // test double; the text is the point
	b.publishUsage(&usageHost{err: errors.New("bus closed")}, snapshot)
}

func TestPlanLabelCapitalisesTheFirstLetter(t *testing.T) {
	if planLabel("") != "" || planLabel("max") != "Max" || planLabel("Team") != "Team" {
		t.Errorf("labels %q %q %q", planLabel(""), planLabel("max"), planLabel("Team"))
	}
}
