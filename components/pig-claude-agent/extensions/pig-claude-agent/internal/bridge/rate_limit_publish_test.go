package bridge

import "testing"

type publishingHost struct {
	fakeHost

	data     map[string]any
	snapshot UsageSnapshot
}

func (h *publishingHost) Publish(_ string, data any) error {
	h.data, _ = data.(map[string]any)

	return nil
}

func (h *publishingHost) PublishUsage(s UsageSnapshot) error {
	h.snapshot = s

	return nil
}

func TestParseRateLimitInfo_PublishesAndRefreshes(t *testing.T) {
	info := parseRateLimitInfo(map[string]any{
		"status": "allowed", "utilization": 0.4, "resetsAt": 9.0, "isUsingOverage": true,
		"unifiedWindows": map[string]any{"five_hour": map[string]any{"utilization": 0.4}, "bad": 1},
	})
	if !info.IsUsingOverage || *info.ResetsAt != 9 || info.UnifiedWindows["bad"] != nil {
		t.Fatalf("info = %+v", info)
	}

	b := New(Deps{AgentDir: t.TempDir()})
	b.SetPlan("pro")

	host := &publishingHost{}
	b.publishRateLimit(host, info)
	b.refreshUsage(t.Context(), host, nil, info.UnifiedWindows)

	if host.data["utilization"] != 0.4 || host.data["resetsAt"] != 9.0 || len(obj(host.data["windows"])) != 1 {
		t.Errorf("published = %v", host.data)
	}

	if host.snapshot.Plan != "Pro" || len(host.snapshot.Limits) != 1 || b.Plan() != "pro" {
		t.Errorf("snapshot = %+v", host.snapshot)
	}
}
