//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

//nolint:cyclop // checks warm wait, cold apply, re-apply and paused
func TestRunWaitsWhileWarmAndAppliesWhenCold(t *testing.T) {
	c := index(testMessages(4000, "u", "c:a:grep:x", "c:b:grep:x", "u"))
	s := testSettings()
	p := resolve(Model{Provider: "anthropic", ID: "claude-sonnet-4-6"}, 0)
	l := newLedger()

	warm := run(c, s, l, p, moment{Since: time.Minute}, true, 10)
	if warm.Verdict.Apply || len(warm.Replace) != 0 || len(warm.Fresh) != 1 {
		t.Fatalf("warm: %+v", warm)
	}

	cold := run(c, s, l, p, moment{Since: time.Hour}, true, 10)
	if !cold.Verdict.Apply || cold.Verdict.Warm || len(cold.Replace) != 1 || cold.Removed[kindDuplicate] <= 0 {
		t.Fatalf("cold: %+v", cold)
	}

	l.apply(cold.Fresh, cold.FreshKinds)

	again := run(c, s, l, p, moment{Since: time.Minute}, true, 10)

	at := c.ByID["a"].Result
	if len(again.Replace) != 1 || len(again.Fresh) != 0 || again.Replace[at] != cold.Replace[at] {
		t.Fatalf("re-apply: %+v", again)
	}

	paused := run(c, s, l, p, moment{Since: time.Hour}, false, 10)
	if len(paused.Replace) != 1 || paused.Verdict.Reason != "" {
		t.Fatalf("paused: %+v", paused)
	}
}

func TestProtectedToolKeepsItsOutputEvenWhenApplied(t *testing.T) {
	c := index(testMessages(4000, "u", "c:a:grep:x", "c:b:grep:x", "u"))
	s := testSettings()
	s.Protect.Tools = []string{"grep"}
	p := resolve(Model{Provider: "anthropic", ID: "claude-sonnet-4-6"}, 0)
	l := newLedger()
	l.apply(map[string]string{"a": "x"}, map[string]string{"a": kindCompress})

	if plan := run(c, s, l, p, moment{}, false, 10); len(plan.Replace) != 0 {
		t.Errorf("a protected tool must keep its output: %+v", plan)
	}
}

func TestRewriteDeterministicMessages(t *testing.T) {
	cfg := testSettings()
	model := Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}
	messages := testMessages(4000, "u", "c:a:grep:x", "u", "c:b:grep:x", "u")
	s := testState(cfg)
	s.Invalidate()

	first := s.Rewrite(Request{Messages: messages, Model: model})
	second := s.Rewrite(Request{Messages: messages, Model: model})

	if first.Messages == nil || second.Messages == nil {
		t.Fatalf("messages nil: first=%v second=%v", first.Messages, second.Messages)
	}

	a, err := json.Marshal(first.Messages)
	if err != nil {
		t.Fatal(err)
	}

	b, err := json.Marshal(second.Messages)
	if err != nil {
		t.Fatal(err)
	}

	if string(a) != string(b) {
		t.Fatalf("messages differ between requests:\n%s\n%s", a, b)
	}
}

func TestRewriteDynamicHorizonUsesGrowth(t *testing.T) {
	cfg := testSettings(func(s *Settings) { s.ContextCap.MaxTokens = 50_000 })
	s := testState(cfg)
	s.mu.Lock()
	s.growthSum, s.growthCount = 10_000, 1
	s.mu.Unlock()

	messages := testMessages(4000, "u", "c:a:grep:x", "u", "c:b:grep:x", "u")
	model := Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}

	s.Invalidate()
	s.Rewrite(Request{Messages: messages, Model: model})

	s.mu.Lock()
	horizon := s.verdict.Horizon
	s.mu.Unlock()

	// Context is around 1000 tokens, cap 50k, average growth 10k -> (50k - ~1000) / 10k = 4.
	if horizon != 4 {
		t.Fatalf("dynamic horizon = %d, want 4", horizon)
	}
}

func stampAssistants(messages []any, at time.Time) {
	for i := range slices.Backward(messages) {
		msg := object(messages[i])
		if msg["role"] == "assistant" {
			msg["timestamp"] = float64(at.UnixMilli())

			return
		}
	}
}

func TestQueueWaitsWarmAndAppliesWhenCold(t *testing.T) {
	cfg := testSettings()
	messages := testMessages(4000, "u", "c:a:grep:x", "u", "c:b:grep:x", "u")
	model := Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}
	now := time.Unix(1_700_000_000, 0)
	s := testState(cfg)
	s.SetClock(func() time.Time { return now })
	s.mu.Lock()
	s.queue = Queued{
		Order: []string{"a"}, Calls: map[string]string{"a": "queued"},
		Kinds: map[string]string{"a": kindCompress}, Tokens: 100,
	}
	s.mu.Unlock()
	stampAssistants(messages, now.Add(-time.Minute))

	warm := s.Rewrite(Request{Messages: messages, Model: model})
	if warm.Messages != nil || warm.Save != nil || warm.Queue != nil {
		t.Fatalf("warm queue should wait: %+v", warm)
	}

	if s.queueCopy().Count() != 1 {
		t.Fatal("queue should remain")
	}

	stampAssistants(messages, now.Add(-10*time.Minute))

	cold := s.Rewrite(Request{Messages: messages, Model: model})
	if cold.Queue == nil || cold.Save == nil || cold.Save.Calls["a"] != "queued" {
		t.Fatalf("cold queue apply = %+v", cold)
	}

	if s.queueCopy().Count() != 0 {
		t.Fatal("queue should be cleared")
	}
}

func TestModelChangeInvalidatesWarmCache(t *testing.T) {
	cfg := testSettings()
	messages := testMessages(4000, "u", "c:a:grep:x", "u", "c:b:grep:x", "u")
	now := time.Unix(1_700_000_000, 0)

	for i := range slices.Backward(messages) {
		if object(messages[i])["role"] == roleAssistant {
			assistant := object(messages[i])
			assistant["provider"] = "anthropic"
			assistant["model"] = "old-model"
			assistant["timestamp"] = float64(now.UnixMilli())

			break
		}
	}

	s := testState(cfg)
	s.SetClock(func() time.Time { return now })
	out := s.Rewrite(Request{
		Messages: messages, Model: Model{Provider: "anthropic", ID: "claude-sonnet-5-5"},
		CurrentProvider: "anthropic", CurrentModel: "claude-sonnet-5-5",
	})

	if out.Save == nil || out.Messages == nil {
		t.Fatalf("model change should allow a prune: %+v", out)
	}
}

//nolint:cyclop // checks no nudge below threshold, non-user boundary, disabled mode, text and no injection
func TestNudgeIsCreatedWithoutInjectingIntoThePrompt(t *testing.T) {
	cfg := testSettings(func(s *Settings) { s.Compress.Enabled = true })
	model := Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}
	messages := testMessages(4000, "u", "c:a:read:a.txt", "c:b:read:a.txt", "u")
	now := time.Unix(1_700_000_000, 0)
	s := testState(cfg)
	s.SetClock(func() time.Time { return now })
	s.Invalidate()

	// A big user message puts the context above the nudge threshold without making a tool result.
	messages[len(messages)-1] = map[string]any{"role": "user", "content": strings.Repeat("x", 600_000)}

	out := s.Rewrite(Request{Messages: messages, Model: model})
	if out.Nudge == nil || out.Messages == nil {
		t.Fatalf("nudge rewrite = %+v", out)
	}

	if !strings.Contains(out.Nudge.Text, "crush_compress") || out.Nudge.Tokens <= 150_000 {
		t.Fatalf("nudge = %+v", out.Nudge)
	}

	for _, raw := range out.Messages {
		msg := object(raw)
		if msg["role"] == "custom" && msg["customType"] == NudgeCustomType {
			t.Fatalf("nudge must not be injected into context messages: %v", msg)
		}
	}

	out2 := s.Rewrite(Request{Messages: messages, Model: model})
	if out2.Nudge != nil || out2.Messages == nil {
		t.Fatalf("second rewrite should not create another nudge: %+v", out2)
	}

	a, err := json.Marshal(out.Messages)
	if err != nil {
		t.Fatal(err)
	}

	b, err := json.Marshal(out2.Messages)
	if err != nil {
		t.Fatal(err)
	}

	if string(a) != string(b) {
		t.Fatalf("rewrites not stable:\n%s\n%s", a, b)
	}
}
