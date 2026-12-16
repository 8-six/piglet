//nolint:goconst // test fixtures repeat literal keys, model names and tool names
package engine

import (
	"encoding/json"
	"testing"
	"time"
)

//nolint:cyclop,gocognit,funlen // checks restored placeholders, stats and replay determinism
func TestRestoreReappliesSamePlaceholdersAndStats(t *testing.T) {
	cfg := testSettings()
	model := Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}
	messages := testMessages(4000, "u", "c:a:grep:x", "u", "c:b:grep:x", "u")
	s := testState(cfg)
	s.Invalidate()

	first := s.Rewrite(Request{Messages: messages, Model: model})
	if first.Save == nil || first.Messages == nil {
		t.Fatalf("first rewrite = %+v", first)
	}

	p1 := contentText(object(first.Messages[2]))
	if p1 == "" || p1 == contentText(object(messages[2])) {
		t.Fatalf("first placeholder = %q", p1)
	}

	stats, ok := s.StatsToSave()
	if !ok || stats.Requests != 1 {
		t.Fatalf("stats = %+v %v", stats, ok)
	}

	rawEntry, err := json.Marshal(map[string]any{"type": "custom", "customType": EntryType, "data": *first.Save})
	if err != nil {
		t.Fatal(err)
	}

	rawStats, err := json.Marshal(map[string]any{"type": "custom", "customType": StatsType, "data": stats})
	if err != nil {
		t.Fatal(err)
	}

	restored := testState(cfg)
	restored.Restore([]json.RawMessage{rawEntry, rawStats})

	if got, ok := restored.StatsToSave(); !ok || got.Requests != 1 || got.NetSavings != stats.NetSavings {
		t.Fatalf("restored stats after Restore = %+v %v", got, ok)
	}

	second := restored.Rewrite(Request{Messages: messages, Model: model})
	if second.Messages == nil || second.Save != nil {
		t.Fatalf("second rewrite = %+v", second)
	}

	if got := contentText(object(second.Messages[2])); got != p1 {
		t.Fatalf("restored placeholder = %q, want %q", got, p1)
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
		t.Fatalf("messages differ after restore:\n%s\n%s", a, b)
	}

	if got, ok := restored.StatsToSave(); !ok || got.Requests != 2 || got.NetSavings != 2*stats.NetSavings {
		t.Fatalf("restored stats after replay = %+v %v", got, ok)
	}
}

func contentText(m map[string]any) string {
	blocks := list(m["content"])
	if len(blocks) == 0 {
		s, _ := m["content"].(string)

		return s
	}

	block := object(blocks[0])
	text, _ := block["text"].(string)

	return text
}

func TestObservedTTLKeyedByProviderAndModel(t *testing.T) {
	s := NewState()
	at := time.Unix(1_700_000_000, 0)

	s.MessageEnd(map[string]any{
		"message": map[string]any{
			"role": "assistant", "provider": "anthropic", "model": "m1", "timestamp": float64(at.UnixMilli()),
			"usage": map[string]any{"cacheWrite": 100, "cacheWrite1h": 100},
		},
	})
	s.MessageEnd(map[string]any{
		"message": map[string]any{
			"role": "assistant", "provider": "openai", "model": "m2", "timestamp": float64(at.UnixMilli()),
			"usage": map[string]any{"cacheWrite": 100, "cacheWrite1h": 0},
		},
	})

	m1 := Model{Provider: "anthropic", ID: "m1"}
	m2 := Model{Provider: "openai", ID: "m2"}

	if got := s.observedTTLFor(m1); got != time.Hour {
		t.Errorf("m1 ttl = %s", got)
	}

	if got := s.observedTTLFor(m2); got != 5*time.Minute {
		t.Errorf("m2 ttl = %s", got)
	}

	if got := s.observedTTLFor(Model{Provider: "anthropic", ID: "m2"}); got != 0 {
		t.Errorf("same model different provider ttl = %s", got)
	}

	if got := resolve(m1, s.observedTTLFor(m1)).TTL; got != time.Hour {
		t.Errorf("resolve m1 = %s", got)
	}

	if got := resolve(m2, s.observedTTLFor(m2)).TTL; got != 5*time.Minute {
		t.Errorf("resolve m2 = %s", got)
	}

	s.mu.Lock()
	last := s.lastAt
	s.mu.Unlock()

	if !last.Equal(at) {
		t.Errorf("lastAt = %s, want %s", last, at)
	}

	s.Restore(nil)

	if got := s.observedTTLFor(m1); got != 0 {
		t.Errorf("restore should clear observed TTL: %s", got)
	}
}

func TestMessageEndIgnoresNonAssistantAndFallsBackToLastModel(t *testing.T) {
	s := NewState()
	s.MessageEnd(map[string]any{"message": map[string]any{"role": "user", "content": "hi"}})

	s.mu.Lock()
	if !s.lastAt.IsZero() {
		t.Error("user message must not set lastAt")
	}

	s.lastModel = Model{Provider: "p", ID: "m"}
	s.mu.Unlock()

	s.MessageEnd(map[string]any{"message": map[string]any{
		"role": "assistant", "usage": map[string]any{"cacheWrite": 10, "cacheWrite1h": 10},
	}})

	if got := s.observedTTLFor(Model{Provider: "p", ID: "m"}); got != time.Hour {
		t.Errorf("fallback model ttl = %s", got)
	}
}

func TestSelectModelRekeysObservedTTLToNewModel(t *testing.T) {
	s := NewState()
	at := time.Unix(1_700_000_000, 0)

	s.MessageEnd(map[string]any{
		"message": map[string]any{
			"role": "assistant", "provider": "anthropic", "model": "m1", "timestamp": float64(at.UnixMilli()),
			"usage": map[string]any{"cacheWrite": 100, "cacheWrite1h": 100},
		},
	})

	oldModel := Model{Provider: "anthropic", ID: "m1"}
	newModel := Model{Provider: "openai", ID: "m2"}

	s.SelectModel(newModel)

	if got := s.observedTTLFor(newModel); got != 0 {
		t.Fatalf("new model inherited old TTL: %s", got)
	}

	s.mu.Lock()
	lastModel, prof := s.lastModel, s.prof
	s.mu.Unlock()

	want := resolve(newModel, 0)
	if lastModel != newModel || prof != want {
		t.Fatalf("selected model = %+v profile = %+v, want %+v %+v", lastModel, prof, newModel, want)
	}

	// A response that omits provider/model keys its observed TTL under the newly selected model.
	s.MessageEnd(map[string]any{"message": map[string]any{
		"role": "assistant", "usage": map[string]any{"cacheWrite": 10, "cacheWrite1h": 0},
	}})

	if got := s.observedTTLFor(newModel); got != 5*time.Minute {
		t.Fatalf("new model TTL = %s, want 5m", got)
	}

	if got := s.observedTTLFor(oldModel); got != time.Hour {
		t.Fatalf("old model TTL = %s, want 1h", got)
	}
}

func TestInvalidateForcedAndPausedReset(t *testing.T) {
	cfg := testSettings()
	s := testState(cfg)
	s.Invalidate()
	s.mu.Lock()
	s.forced = true
	s.paused = true
	s.mu.Unlock()

	messages := testMessages(4000, "u", "c:a:grep:x", "u", "c:b:grep:x", "u")
	s.Rewrite(Request{Messages: messages, Model: Model{Provider: "anthropic", ID: "claude-sonnet-5-5"}})

	s.mu.Lock()
	invalidated, forced := s.invalidated, s.forced
	s.mu.Unlock()

	if invalidated || forced {
		t.Fatalf("flags should be cleared: invalidated=%v forced=%v", invalidated, forced)
	}

	err := s.Command("on")
	if err != nil {
		t.Fatal(err)
	}

	s.mu.Lock()
	paused := s.paused
	s.mu.Unlock()

	if paused {
		t.Fatal("on should unpause")
	}

	err = s.Command("off")
	if err != nil {
		t.Fatal(err)
	}

	err = s.Command("bogus")
	if err == nil {
		t.Fatal("bogus command should fail")
	}
}

//nolint:cyclop // checks reset of every state field
func TestRestoreResetsSessionState(t *testing.T) {
	s := testState(testSettings())

	err := s.Command("off")
	if err != nil {
		t.Fatal(err)
	}

	err = s.Command("now")
	if err != nil {
		t.Fatal(err)
	}

	s.Invalidate()
	s.mu.Lock()
	s.queue = Queued{Order: []string{"a"}, Calls: map[string]string{"a": "x"}}
	s.nudges = []Nudge{{Text: "n", Tokens: 150_000}}
	s.preExpiry.active = true
	s.growthSum, s.growthCount, s.lastTotal = 100, 2, 500
	s.warmPending, s.window = true, 300_000
	s.mu.Unlock()

	s.Restore(nil)

	s.mu.Lock()
	defer s.mu.Unlock()

	if s.paused || s.forced || s.invalidated || s.queue.Count() != 0 || len(s.nudges) != 0 ||
		s.preExpiry.active || s.growthSum != 0 || s.growthCount != 0 || s.lastTotal != 0 ||
		s.warmPending || s.window != 0 {
		t.Fatalf("state not reset: %+v", s)
	}
}
