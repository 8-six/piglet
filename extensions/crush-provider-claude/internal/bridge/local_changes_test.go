package bridge

import "testing"

type publishingHost struct {
	fakeHostForPublish

	channel string
	data    map[string]any
}

type fakeHostForPublish struct{}

func (fakeHostForPublish) Notify(string, string)         {}
func (fakeHostForPublish) SessionID() (string, error)    { return "s", nil }
func (fakeHostForPublish) Cwd() string                   { return "" }
func (fakeHostForPublish) AgentDir() string              { return "" }
func (fakeHostForPublish) ConfigDirName() string         { return "" }
func (fakeHostForPublish) SystemPrompt() (string, error) { return "", nil }
func (fakeHostForPublish) Mode() string                  { return "print" }

func (h *publishingHost) Publish(channel string, data any) error {
	h.channel = channel
	h.data, _ = data.(map[string]any)

	return nil
}

func TestPublishRateLimit(t *testing.T) {
	u, r, wu := 0.82, 1700000000.0, 0.5
	info := RateLimitInfo{
		Status: "allowed_warning", RateLimitType: "five_hour", Utilization: &u, ResetsAt: &r,
		UnifiedWindows: map[string]*UsageWindow{"five_hour": {Utilization: &wu}},
	}

	h := &publishingHost{}
	(&Bridge{}).publishRateLimit(h, info)

	if h.channel != RateLimitChannel || h.data["status"] != "allowed_warning" || h.data["utilization"] != 0.82 {
		t.Fatalf("published %q %v", h.channel, h.data)
	}

	headers := h.data["headers"].(map[string]string)
	if headers["anthropic-ratelimit-unified-status"] != "allowed_warning" {
		t.Errorf("headers %v", headers)
	}

	windows := h.data["windows"].(map[string]any)
	if mustAs[map[string]any](t, windows["five_hour"])["utilization"] != 0.5 {
		t.Errorf("windows %v", windows)
	}

	// A host without the event bus is skipped.
	(&Bridge{}).publishRateLimit(fakeHostForPublish{}, info)
}

func TestUsageReportsCacheWrite1h(t *testing.T) {
	u := parseSdkUsage(map[string]any{
		"input_tokens": 10.0, "cache_creation_input_tokens": 300.0,
		"cache_creation": map[string]any{"ephemeral_1h_input_tokens": 300.0, "ephemeral_5m_input_tokens": 0.0},
	})

	output := map[string]any{}
	updateUsage(output, u, map[string]any{})

	usage := output["usage"].(map[string]any)
	if usage["cacheWrite1h"] != 300 || usage["cacheWrite"] != 300 {
		t.Errorf("usage %v", usage)
	}
}
