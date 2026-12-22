package pigclaudeagent

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/bridge"
)

func TestQuotaOf_GroupsModelWindows(t *testing.T) {
	q, ok := quotaOf(bridge.UsageSnapshot{Plan: "Max", UpdatedAt: 1, Limits: []bridge.UsageLimit{
		{ID: "a", Label: "5h", Group: bridge.GroupSession, Utilization: 10},
		{ID: "b", Label: "Opus 5h", Group: bridge.GroupSession, Model: "Opus"},
		{ID: "c", Label: "Opus", Group: bridge.GroupWeekly, Model: "Opus"},
		{ID: "d", Label: "?", Group: "other"},
	}})

	if !ok || q.Provider != ProviderID || len(q.Windows) != 2 || len(q.Models) != 1 {
		t.Fatalf("quota = %+v", q)
	}

	if q.Windows[0].Seconds != sessionSeconds || q.Windows[1].Seconds != 0 {
		t.Errorf("windows = %+v", q.Windows)
	}

	if got := q.Models[0].Windows; len(got) != 2 || got[1].Seconds != weeklySeconds {
		t.Errorf("model = %+v", got)
	}

	if _, ok = quotaOf(bridge.UsageSnapshot{}); ok || (host{}).PublishUsage(bridge.UsageSnapshot{}) != nil {
		t.Error("an empty snapshot was published")
	}
}
