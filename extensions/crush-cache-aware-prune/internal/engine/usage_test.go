//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"encoding/json"
	"testing"
	"time"
)

func TestMessageEndRealUsageAttributesRebuildCost(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	s := testState(testSettings())
	s.SetClock(func() time.Time { return now })
	s.ledger.request(map[string]int{kindDuplicate: 10_000})

	// First response establishes the previous prompt size: 1k input + 2k cache read = 3k prompt.
	s.MessageEnd(map[string]any{"message": map[string]any{
		"role": "assistant", "provider": "anthropic", "model": "m",
		"usage": map[string]any{"input": 1_000, "cacheRead": 2_000, "cacheWrite": 0},
	}})

	s.markWarmApply()

	// The response after the warm apply reads 1k from cache of a 2.5k prompt: 1.5k real cache-miss tokens.
	s.MessageEnd(map[string]any{"message": map[string]any{
		"role": "assistant", "provider": "anthropic", "model": "m",
		"usage": map[string]any{"input": 0, "cacheRead": 1_000, "cacheWrite": 1_500},
	}})

	st := s.ledger.snapshot()
	if st.RebuildCost != 1_500 || st.NetSavings != 8_500 || st.WarmApplies != 1 {
		t.Fatalf("real usage stats = %+v", st)
	}

	// A later response with no pending warm apply adds nothing to the rebuild cost.
	s.MessageEnd(map[string]any{"message": map[string]any{
		"role": "assistant", "provider": "anthropic", "model": "m",
		"usage": map[string]any{"input": 5_000, "cacheRead": 0, "cacheWrite": 0},
	}})

	if got := s.ledger.snapshot(); got.RebuildCost != 1_500 {
		t.Fatalf("rebuild cost after ordinary response = %+v", got)
	}

	s.mu.Lock()
	lastAt := s.lastAt
	s.mu.Unlock()

	if !lastAt.Equal(now) {
		t.Fatalf("fallback timestamp = %s, want injected clock %s", lastAt, now)
	}
}

func TestObserveUsageCountsWarmWritesAndKeysTTLByProviderAndModel(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	s := testState(testDefaultsForUsage())
	s.SetClock(func() time.Time { return now })

	assistantAt := now.Add(-10 * time.Minute)
	warmAt := now.Add(-time.Minute)
	shortAt := now.Add(-2 * time.Minute)
	raws := []json.RawMessage{
		mustJSON(t, map[string]any{
			"type": "message",
			"message": map[string]any{
				"role": "assistant", "provider": "anthropic", "model": "long-model",
				"timestamp": assistantAt.UnixMilli(),
				"usage":     map[string]any{"input": 1_000, "cacheRead": 2_000, "cacheWrite": 400},
			},
		}),
		mustJSON(t, map[string]any{
			"type": "usage", "kind": "cache_warm", "provider": "openai", "model": "short-model",
			"timestamp": shortAt.Format(time.RFC3339Nano),
			"usage":     map[string]any{"input": 0, "cacheRead": 1_000, "cacheWrite": 50, "cacheWrite1h": 0},
		}),
		mustJSON(t, map[string]any{
			"type": "usage", "kind": "cache_warm", "provider": "anthropic", "model": "long-model",
			"timestamp": warmAt.Format(time.RFC3339Nano),
			"usage":     map[string]any{"input": 0, "cacheRead": 2_000, "cacheWrite": 100, "cacheWrite1h": 100},
		}),
	}

	s.Restore(raws)

	long := Model{Provider: "anthropic", ID: "long-model"}
	short := Model{Provider: "openai", ID: "short-model"}

	if got := s.observedTTLFor(long); got != time.Hour {
		t.Fatalf("long model TTL = %s, want 1h", got)
	}

	if got := s.observedTTLFor(short); got != 5*time.Minute {
		t.Fatalf("short model TTL = %s, want 5m", got)
	}

	if got := s.observedTTLFor(Model{Provider: "openai", ID: "long-model"}); got != 0 {
		t.Fatalf("same id under another provider TTL = %s, want 0", got)
	}

	s.mu.Lock()
	lastAt, prevPrompt := s.lastAt, s.prevPrompt
	s.mu.Unlock()

	// The newer cache_warm entry at -1m refreshes the last response time, and its prompt becomes the usage baseline.
	if !lastAt.Equal(warmAt) || prevPrompt != 2_100 {
		t.Fatalf("lastAt = %s prevPrompt = %d, want %s and 2100", lastAt, prevPrompt, warmAt)
	}

	figures := s.Figures(long, 300_000, nil, CompactionSettings{Enabled: true, ReserveTokens: 16_384})
	if figures.CacheState != "warm" || figures.LastResponseAt != warmAt.UnixMilli() {
		t.Fatalf("cache after warm write = %+v", figures)
	}
}

func TestObserveUsageResetsBaselineOnModelChangeAndCompaction(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	assistant := map[string]any{
		"type": "message",
		"message": map[string]any{
			"role": "assistant", "provider": "anthropic", "model": "old",
			"timestamp": now.UnixMilli(),
			"usage":     map[string]any{"input": 1_000, "cacheRead": 2_000},
		},
	}

	for _, entryType := range []string{"model_change", "compaction", "branch_summary"} {
		s := testState(testDefaultsForUsage())
		s.Restore([]json.RawMessage{
			mustJSON(t, assistant),
			mustJSON(t, map[string]any{"type": entryType}),
		})

		s.mu.Lock()
		prevPrompt := s.prevPrompt
		s.mu.Unlock()

		if prevPrompt != 0 {
			t.Errorf("%s should reset the prompt baseline, got %d", entryType, prevPrompt)
		}
	}
}

func testDefaultsForUsage() Settings { return Defaults() }

func mustJSON(t *testing.T, value any) json.RawMessage {
	t.Helper()

	raw, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}

	return raw
}
