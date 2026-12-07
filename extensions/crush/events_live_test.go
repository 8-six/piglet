package crush

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush/internal/stats"
)

func TestStoreQuotaKeepsOnePerProvider(t *testing.T) {
	var s state

	window := []any{map[string]any{"label": "5h", "used": 3}}

	_ = s.storeQuota(map[string]any{"provider": "a", "updatedAt": 1, "windows": window})
	_ = s.storeQuota(map[string]any{"provider": "a", "updatedAt": 2, "windows": window})
	_ = s.storeQuota(map[string]any{"provider": "b", "windows": window})
	_ = s.storeQuota(map[string]any{"provider": "c"})

	if len(s.quotas) != 2 || s.quotas["a"].UpdatedAt != 2 {
		t.Errorf("quotas = %+v, want a (latest) and b, and nothing for a payload without windows", s.quotas)
	}

	if got := string(s.quotaRaw("b")); !strings.Contains(got, `"provider":"b"`) {
		t.Errorf("quotaRaw(b) = %s", got)
	}

	if s.quotaRaw("other") != nil {
		t.Error("another provider's quota was relayed")
	}
}

func TestStoreTodosAndLSPsDecodeTheWirePayload(t *testing.T) {
	var s state

	_ = s.storeTodos(map[string]any{"todos": []any{map[string]any{"content": "a", "status": "pending"}}})
	_ = s.storeLSPs(map[string]any{"servers": []any{map[string]any{"name": "gopls", "state": "ready", "errors": 2}}})

	if len(s.todos) != 1 || s.todos[0].Content != "a" {
		t.Errorf("todos = %+v", s.todos)
	}

	if len(s.lsps) != 1 || s.lsps[0].Name != "gopls" || s.lsps[0].Errors != 2 {
		t.Errorf("lsps = %+v", s.lsps)
	}

	_ = s.storeTodos(map[string]any{"todos": "broken"})

	if len(s.todos) != 1 {
		t.Error("a payload that cannot be read replaced the list")
	}
}

func TestStoreRawRelaysTheReportAsItCame(t *testing.T) {
	var s state

	err := s.storeRaw(&s.prune, "prune report", map[string]any{"enabled": true})
	if err != nil || string(s.prune) != `{"enabled":true}` {
		t.Errorf("prune = %s, %v", s.prune, err)
	}

	err = s.storeRaw(&s.agents, "agents report", func() {})
	if err == nil || !strings.Contains(err.Error(), "agents report") {
		t.Errorf("an unencodable report gave %v, want an error naming it", err)
	}

	if s.agents != nil {
		t.Error("a failed store changed the report")
	}
}

func TestSettingsTabsAreKeptByIDAndSorted(t *testing.T) {
	var s state

	for _, page := range []map[string]any{
		{"id": "b", "order": 2},
		{"id": "a", "order": 2},
		{"id": "c", "order": 1},
		{"order": 9},
		{"id": "a", "order": 2, "x": 1},
	} {
		err := s.storeSettingsTab(page)
		if err != nil {
			t.Fatal(err)
		}
	}

	pages := s.settingsTabs()
	ids := make([]string, 0, len(pages))

	for _, raw := range pages {
		var page settingsTab

		err := json.Unmarshal(raw, &page)
		if err != nil {
			t.Fatal(err)
		}

		ids = append(ids, page.ID)
	}

	if strings.Join(ids, ",") != "c,a,b" {
		t.Errorf("pages = %v, want c,a,b (order, then id; no page without an id; a repeat replaces)", ids)
	}

	if !strings.Contains(string(s.settingsTabs()[1]), `"x":1`) {
		t.Error("the repeated page did not replace the first")
	}
}

func TestStoreSettingsTabRejectsAPayloadItCannotDecode(t *testing.T) {
	var s state

	err := s.storeSettingsTab(map[string]any{"id": 5})
	if err == nil {
		t.Error("an id that is not a string was accepted")
	}
}

func TestModelSelectRepublishesTheCurrentModel(t *testing.T) {
	h, path := session(t, hosttest.Options{})
	h.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"})

	h.Push(map[string]any{"model": map[string]any{"id": "sonnet", "provider": "anthropic"}})

	if res := h.Event(sdk.EventModelSelect, map[string]any{}); res.Error != nil {
		t.Fatalf("handler failed: %s", res.Error.Message)
	}

	if live := readLive(t, path); live.Models == nil || live.Models.Current != "anthropic/sonnet" {
		t.Errorf("models = %+v, want the newly selected model", live.Models)
	}
}

func TestStreamedMessagesFeedTheLiveFile(t *testing.T) {
	h, path := session(t, hosttest.Options{})
	h.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"})

	assistant := func(output int) map[string]any {
		return map[string]any{"message": map[string]any{"role": "assistant", "usage": map[string]any{"output": output}}}
	}

	h.Event(sdk.EventMessageStart, assistant(0))
	time.Sleep(stats.MinSpeedTime + 50*time.Millisecond)

	h.Event(sdk.EventMessageEnd, assistant(100))

	got := readLive(t, path).Stats
	if got == nil || len(got.Speeds) != 1 || got.Speeds[0] <= 0 || got.EndedAt == 0 {
		t.Fatalf("stats = %+v, want one speed sample and an end time after an assistant message", got)
	}
}

func TestUserMessagesLeaveTheSpeedAlone(t *testing.T) {
	h, path := session(t, hosttest.Options{})
	h.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"})

	user := map[string]any{"message": map[string]any{"role": "user", "usage": map[string]any{"output": 50}}}
	h.Event(sdk.EventMessageStart, user)
	h.Event(sdk.EventMessageEnd, user)

	if got := readLive(t, path).Stats; got != nil {
		t.Errorf("stats = %+v, want none from a user message", got)
	}
}
