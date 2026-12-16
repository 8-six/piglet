//nolint:goconst // test fixtures repeat literal message keys and tool names
package engine

import (
	"encoding/json"
	"errors"
	"math"
	"strings"
	"testing"
	"time"
)

func compressState(cfg Settings, messages []any) (*State, Model) {
	now := time.Unix(1_700_000_000, 0)
	s := testState(cfg)
	s.SetClock(func() time.Time { return now })
	s.mu.Lock()
	s.snapshot = snapshotOf(index(messages))
	s.lastAt = now.Add(-time.Second)
	s.mu.Unlock()

	return s, Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}
}

func coldCompressState(cfg Settings, messages []any) (*State, Model) {
	s, model := compressState(cfg, messages)
	s.mu.Lock()
	s.lastAt = s.now().Add(-10 * time.Minute)
	s.mu.Unlock()

	return s, model
}

func compressParams(ids ...string) map[string]any {
	list := make([]any, len(ids))
	for i, id := range ids {
		list[i] = id
	}

	return map[string]any{"tool_call_ids": list, "summary": "kept the paths"}
}

//nolint:cyclop // checks apply, ledger, usage cost, rebuild and net savings
func TestCompressWarmFormulaApplies(t *testing.T) {
	cfg := testSettings()
	messages := testMessages(4000, "u", "c:a:read:big.txt")
	s, model := compressState(cfg, messages)

	res, err := s.Compress(model, compressParams("a"))
	if err != nil {
		t.Fatal(err)
	}

	if res.Applied != 1 || res.Queued != 0 || res.Entry == nil || res.Queue != nil || !res.Warm {
		t.Fatalf("result = %+v", res)
	}

	if _, kind, ok := s.ledger.get("a"); !ok || kind != kindCompress {
		t.Fatalf("ledger = %q %v", kind, ok)
	}

	st := s.ledger.snapshot()
	if st.WarmApplies != 1 || st.RebuildCost != 0 {
		t.Fatalf("stats before response usage = %+v", st)
	}

	s.mu.Lock()
	s.prevPrompt = 5_000
	s.mu.Unlock()
	s.MessageEnd(map[string]any{"message": map[string]any{
		"role": "assistant", "provider": model.Provider, "model": model.ID,
		"usage": map[string]any{"input": 0, "cacheRead": 3_000, "cacheWrite": 2_000},
	}})

	if got := s.ledger.snapshot(); got.RebuildCost != 2_000 || got.NetSavings != st.NetSavings-2_000 {
		t.Fatalf("real usage stats = %+v", got)
	}
}

//nolint:gocognit,cyclop,funlen // covers queueing, restore, freeing and applying
func TestCompressWarmFormulaFailureQueuesAndAppliesFree(t *testing.T) {
	cfg := testSettings()
	messages := []any{
		map[string]any{"role": "user", "content": "go"},
		map[string]any{"role": "assistant", "content": []any{
			map[string]any{"type": "toolCall", "id": "a", "name": "read", "arguments": map[string]any{"path": "big.txt"}},
		}},
		map[string]any{
			"role": "toolResult", "toolCallId": "a",
			"content": []any{map[string]any{"type": "text", "text": strings.Repeat("x", 4000)}},
		},
		map[string]any{"role": "user", "content": strings.Repeat("y", 400_000)},
	}

	s, model := compressState(cfg, messages)

	res, err := s.Compress(model, compressParams("a"))
	if err != nil {
		t.Fatal(err)
	}

	if res.Queued != 1 || res.Applied != 0 || res.Queue == nil || res.Entry != nil {
		t.Fatalf("queued result = %+v", res)
	}

	if res.Reason == "" || !strings.Contains(res.Reason, "queued") {
		t.Fatalf("reason = %q", res.Reason)
	}

	if _, _, ok := s.ledger.get("a"); ok {
		t.Fatal("queued compression must not be applied yet")
	}

	if got := s.queueCopy(); got.Count() != 1 || got.Order[0] != "a" || got.Tokens <= 0 {
		t.Fatalf("queue = %+v", got)
	}

	raw, err := json.Marshal(map[string]any{"type": "custom", "customType": QueueType, "data": *res.Queue})
	if err != nil {
		t.Fatal(err)
	}

	restarted := testState(cfg)
	restarted.Restore([]json.RawMessage{raw})

	if got := restarted.queueCopy(); got.Count() != 1 || got.Calls["a"] == "" {
		t.Fatalf("restored queue = %+v", got)
	}

	restarted.Invalidate()

	out := restarted.Rewrite(Request{Messages: messages, Model: model})
	if out.Save == nil || len(out.Save.Calls) != 1 || out.Save.Calls["a"] == "" {
		t.Fatalf("applied queue save = %+v", out.Save)
	}

	if out.Queue == nil || out.Queue.Count() != 0 {
		t.Fatalf("queue clear = %+v", out.Queue)
	}

	if restarted.queueCopy().Count() != 0 {
		t.Fatal("queue should be cleared after apply")
	}

	if _, kind, ok := restarted.ledger.get("a"); !ok || kind != kindCompress {
		t.Fatalf("ledger after free moment = %q %v", kind, ok)
	}

	if out.Messages == nil {
		t.Fatal("messages should carry the compressed placeholder")
	}
}

func TestCompressColdAndInvalidatedOverrideFormula(t *testing.T) {
	messages := []any{
		map[string]any{"role": "user", "content": "go"},
		map[string]any{"role": "assistant", "content": []any{
			map[string]any{"type": "toolCall", "id": "a", "name": "read", "arguments": map[string]any{"path": "big.txt"}},
		}},
		map[string]any{
			"role": "toolResult", "toolCallId": "a",
			"content": []any{map[string]any{"type": "text", "text": strings.Repeat("x", 4000)}},
		},
		map[string]any{"role": "user", "content": strings.Repeat("y", 400_000)},
	}
	model := Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}

	cold, _ := coldCompressState(testSettings(), messages)

	res, err := cold.Compress(model, compressParams("a"))
	if err != nil || res.Applied != 1 || res.Warm || res.Entry == nil {
		t.Fatalf("cold = %+v, %v", res, err)
	}

	warm, _ := compressState(testSettings(), messages)
	warm.Invalidate()

	res, err = warm.Compress(model, compressParams("a"))
	if err != nil || res.Applied != 1 || res.Warm || res.Entry == nil {
		t.Fatalf("invalidated = %+v, %v", res, err)
	}
}

//nolint:cyclop // checks each ignored ID class and the nothing-compressible error
func TestCompressIgnoresProtectedUnknownAndInvalid(t *testing.T) {
	messages := []any{
		map[string]any{"role": "user", "content": "go"},
		map[string]any{"role": "assistant", "content": []any{
			map[string]any{"type": "toolCall", "id": "a", "name": "read", "arguments": map[string]any{"path": "big.txt"}},
			map[string]any{"type": "toolCall", "id": "b", "name": "edit", "arguments": map[string]any{"path": "big.txt"}},
		}},
		map[string]any{
			"role": "toolResult", "toolCallId": "a",
			"content": []any{map[string]any{"type": "text", "text": strings.Repeat("x", 4000)}},
		},
		map[string]any{
			"role": "toolResult", "toolCallId": "b",
			"content": []any{map[string]any{"type": "text", "text": strings.Repeat("z", 4000)}},
		},
	}

	s, model := compressState(testSettings(), messages)
	s.Invalidate()

	res, err := s.Compress(model, compressParams("a", "b", "missing", "a"))
	if err != nil {
		t.Fatal(err)
	}

	if res.Applied != 1 || len(res.Ignored) != 3 {
		t.Fatalf("result = %+v", res)
	}

	reasons := map[string]string{}
	for _, item := range res.Ignored {
		reasons[item.ID] = item.Reason
	}

	if reasons["b"] != "protected tool or path" || reasons["missing"] != "unknown tool call" ||
		reasons["a"] != "listed more than once" {
		t.Fatalf("ignored = %+v", res.Ignored)
	}

	if res.Entry == nil || len(res.Entry.Calls) != 1 || res.Entry.Calls["b"] != "" {
		t.Fatalf("entry = %+v", res.Entry)
	}

	none, _ := compressState(testSettings(), messages)
	none.Invalidate()

	_, err = none.Compress(model, compressParams("b", "missing"))
	if !errors.Is(err, ErrNothingCompressible) || !strings.Contains(err.Error(), "protected tool") {
		t.Fatalf("nothing compressible err = %v", err)
	}

	protectedPathCfg := testSettings(func(s *Settings) { s.Protect.Paths = []string{"secret/**"} })
	pmsg := testMessages(4000, "u", "c:a:read:secret/a.txt")
	ps, pm := compressState(protectedPathCfg, pmsg)

	r, err := ps.Compress(pm, compressParams("a"))
	if err == nil || !errors.Is(err, ErrNothingCompressible) ||
		len(r.Ignored) != 1 || r.Ignored[0].Reason != "protected tool or path" {
		t.Fatalf("protected path = %+v, %v", r, err)
	}
}

func TestCompressBelowMinTokensAndNoSnapshot(t *testing.T) {
	cfg := testSettings()
	s, model := compressState(cfg, testMessages(100, "u", "c:a:read:big.txt"))

	_, err := s.Compress(model, compressParams("a"))
	if !errors.Is(err, ErrNothingCompressible) || !strings.Contains(err.Error(), "minTokens") {
		t.Fatalf("minTokens err = %v", err)
	}

	empty, _ := compressState(cfg, nil)

	_, err = empty.Compress(model, compressParams("a"))
	if !errors.Is(err, ErrNothingCompressible) {
		t.Fatalf("no snapshot err = %v", err)
	}

	_, err = s.Compress(model, map[string]any{})
	if !errors.Is(err, ErrCompressArgs) {
		t.Fatalf("args err = %v", err)
	}
}

func TestCompressAcceptanceFormulaTable(t *testing.T) {
	tests := []struct {
		name                  string
		read, write           float64
		horizon, min, s, tail int
		want                  float64
	}{
		// (5*100 + 1.25*1000) / (0.1*10) = 1750, above the 200 floor.
		{name: "formula binds", read: 0.1, write: 1.25, horizon: 10, min: 200, s: 100, tail: 1000, want: 1750},
		// (5*10 + 1.25*100) / (0.1*10) = 175, so the floor of 200 wins.
		{
			name: "minTokens floor", read: 0.1, write: 1.25, horizon: 10, min: 200, s: 10, tail: 100,
			want: 200,
		},
		// (5*100 + 1.25*1000) / (0.05*10) = 3500 for the cheaper read multiple.
		{
			name: "cheaper read doubles requirement", read: 0.05, write: 1.25, horizon: 10, min: 200, s: 100,
			tail: 1000, want: 3500,
		},
		// (5*50 + 1.0*400) / (0.1*20) = 325.
		{name: "horizon twenty", read: 0.1, write: 1.0, horizon: 20, min: 200, s: 50, tail: 400, want: 325},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			p := profile{Read: tt.read, Write: tt.write}
			if got := compressRequired(p, tt.horizon, tt.min, tt.s, tt.tail); got != tt.want {
				t.Fatalf("compressRequired = %.2f, want %.2f", got, tt.want)
			}
		})
	}

	if got := compressRequired(profile{Read: 0.1, Write: 1.25}, 0, 200, 1, 1); !math.IsInf(got, 1) {
		t.Fatalf("zero horizon = %v, want +Inf", got)
	}
}

func TestCompressRestoredAndAlreadyPrunedIgnored(t *testing.T) {
	cfg := testSettings()
	messages := testMessages(4000, "u", "c:a:read:one.txt", "u", "c:b:read:two.txt", "u")
	s, model := compressState(cfg, messages)
	s.ledger.apply(map[string]string{"b": "old"}, map[string]string{"b": kindCompress})
	s.ledger.add(Entry{Restored: []string{"b"}})
	s.Invalidate()

	res, err := s.Compress(model, compressParams("a"))
	if err != nil {
		t.Fatal(err)
	}

	if res.Applied != 1 {
		t.Fatalf("result = %+v", res)
	}

	_, err = s.Compress(model, compressParams("a"))
	if !errors.Is(err, ErrNothingCompressible) || !strings.Contains(err.Error(), "already pruned") {
		t.Fatalf("already pruned err = %v", err)
	}

	_, err = s.Compress(model, compressParams("b"))
	if !errors.Is(err, ErrNothingCompressible) || !strings.Contains(err.Error(), "restored") {
		t.Fatalf("restored err = %v", err)
	}
}
