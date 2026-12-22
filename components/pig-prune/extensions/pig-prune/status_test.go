package pigprune

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

//nolint:cyclop // checks every report field
func TestReportOf_IncludesNewFields(t *testing.T) {
	figures := engine.Figures{
		Enabled: true, Paused: false, Requests: 3, ProfileName: "anthropic (Claude, 5m)", Read: 0.1, Write: 1.25,
		TTL: 5 * time.Minute, TTLObserved: true, Known: true, CacheState: "warm", LastResponseAt: 123,
		Results: map[string]int{"hand": 1}, LastRequest: 100, Tokens: 200, ByKind: map[string]int{"hand": 200},
		FreeBatches: 1, WarmBatches: 1, RebuildCost: 25, NetSavings: 175,
		PendingResults: 1, PendingTokens: 50, QueuedCompress: 2, QueuedTokens: 80,
		Apply: true, Warm: true, Reason: "ok",
		DecisionHorizon: 10, DecisionRemoved: 100, DecisionTail: 200, DecisionMargin: 2,
		DecisionSaving: 50, DecisionRebuild: 40, DecisionPaid: 20,
		CapEnabled: true, CapActive: true, MaxTokens: 250_000, Window: 400_000, Used: 200_000, Percent: 80,
		Compacting: true, Compactions: 1, PreExpiries: 2, CompressEnabled: true, CompressResults: 1,
		NudgeCount: 1, LastNudgeTokens: 150_000, LastNudgeAt: 456,
		SettingsErrors: []string{"bad key"}, SettingsUnknownKeys: []string{"bad"},
	}

	report := reportOf(figures, []engine.Pruned{{ID: "a", Tool: "read", Target: "x", Kind: "hand", Turn: 1, Tokens: 10}})

	if report.Profile.Read != 0.1 || report.Profile.Write != 1.25 || !report.Profile.TTLObserved ||
		report.Applied.RebuildCost != 25 || report.Applied.NetSavings != 175 {
		t.Fatalf("report profile/applied = %+v %+v", report.Profile, report.Applied)
	}

	if !report.Decision.Apply || report.Decision.Horizon != 10 || report.Decision.RebuildCost != 20 ||
		report.Compress.Queued != 2 || report.Compress.QueuedTokens != 80 ||
		report.Nudge.Count != 1 || report.Nudge.LastTokens != 150_000 ||
		len(report.Settings.Errors) != 1 || len(report.Settings.UnknownKeys) != 1 ||
		report.Cap.MaxTokens != 250_000 || report.Cap.PreExpiries != 2 {
		t.Fatalf("report = %+v", report)
	}

	data, err := json.Marshal(report)
	if err != nil {
		t.Fatal(err)
	}

	text := string(data)
	for _, key := range []string{
		`"horizon":10`, `"rebuildCost"`, `"queuedTokens":80`, `"lastTokens":150000`, `"unknownKeys"`,
	} {
		if !strings.Contains(text, key) {
			t.Errorf("report JSON missing %s: %s", key, text)
		}
	}
}
