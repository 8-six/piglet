package bridge

import (
	"strings"
	"testing"
)

func TestResultErrorText_ReadsEveryShape(t *testing.T) {
	for _, tt := range []struct {
		frame map[string]any
		want  string
		ok    bool
	}{
		{map[string]any{"subtype": "success"}, "", false},
		{map[string]any{"subtype": "success", "is_error": true, "result": "bad"}, "bad", true},
		{map[string]any{"subtype": "success", "is_error": true}, "Claude Code reported an error", true},
		{map[string]any{"subtype": "x", "errors": []any{"a", "b"}}, "a\nb", true},
		{map[string]any{"subtype": "x", "error": "c"}, "c", true},
		{map[string]any{"subtype": "max_turns"}, "Claude Code failed: max_turns", true},
		{map[string]any{}, "Claude Code failed: unknown result", true},
	} {
		got, ok := resultErrorText(tt.frame)
		if got != tt.want || ok != tt.ok {
			t.Errorf("%v = %q, %v", tt.frame, got, ok)
		}
	}
}

func TestRateLimitHeaders_NamesTheWindows(t *testing.T) {
	u, reset := 0.5, 10.0

	got := rateLimitHeaders(RateLimitInfo{
		Status: "allowed", ResetsAt: &reset, RateLimitType: "five_hour",
		UnifiedWindows: map[string]*UsageWindow{"seven_day": {Utilization: &u}, "x": nil},
	})
	want := map[string]string{
		"status": "allowed", "reset": "10", "representative-claim": "five_hour", "7d-utilization": "0.5",
	}

	if len(got) != len(want) {
		t.Fatalf("headers = %v", got)
	}

	for k, v := range want {
		if got[rateLimitHeaderPrefix+"-"+k] != v {
			t.Errorf("%s = %q", k, got[rateLimitHeaderPrefix+"-"+k])
		}
	}
}

func TestRateLimitNotice_WarnsOncePerStep(t *testing.T) {
	q := newQueryContext()
	warn := func(utilization float64) string {
		return rateLimitNoticeLocked(q, RateLimitInfo{Status: "allowed_warning", Utilization: &utilization})
	}

	if !strings.Contains(warn(0.80), "80% used") || warn(0.81) != "" || warn(0.86) == "" || warn(0.80) != "" {
		t.Error("the warning steps are wrong")
	}

	rateLimitNoticeLocked(q, RateLimitInfo{Status: "allowed"})

	if warn(0.80) == "" {
		t.Error("allowed did not reset the steps")
	}

	reset := 1.0
	rejected := rateLimitNoticeLocked(q, RateLimitInfo{Status: "rejected", ResetsAt: &reset, IsUsingOverage: true})

	if !strings.Contains(rejected, "Extra Usage until ") || q.rateLimitRejection == nil {
		t.Errorf("rejected = %q", rejected)
	}

	if !strings.Contains(rejectedNotice(RateLimitInfo{}), "(unknown) — resets at unknown") {
		t.Error("unknown values are not worded")
	}
}
