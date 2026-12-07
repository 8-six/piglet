package crush

import (
	"encoding/json"
	"testing"
)

func TestPickFollowsTheProvider(t *testing.T) {
	codex, _ := parseQuota(map[string]any{
		"provider": "openai-codex", "updatedAt": 5, "windows": []any{map[string]any{"label": "5h", "used": 3}},
	})
	bridge, _ := parseQuota(map[string]any{
		"provider": "claude-bridge", "updatedAt": 9, "windows": []any{map[string]any{"label": "5h", "used": 8}},
	})

	all := map[string]quotaEntry{codex.Provider: codex, bridge.Provider: bridge}

	tests := []struct {
		provider string
		want     string
	}{{"openai-codex", "openai-codex"}, {"claude-bridge", "claude-bridge"}, {"openrouter", ""}, {"", "claude-bridge"}}

	for _, tt := range tests {
		got := pickQuota(all, tt.provider)

		switch {
		case tt.want == "" && got != nil:
			t.Errorf("provider %q shows %s's quota", tt.provider, got.Provider)
		case tt.want != "" && (got == nil || got.Provider != tt.want):
			t.Errorf("provider %q picked %v, want %s", tt.provider, got, tt.want)
		default:
		}
	}

	if pickQuota(nil, "") != nil {
		t.Error("no quotas must pick nothing")
	}
}

func TestParseRejectsWhatCannotBeShown(t *testing.T) {
	bad := []any{nil, map[string]any{}, map[string]any{"provider": "p"}, map[string]any{"windows": []any{1}}}

	for _, data := range bad {
		if _, ok := parseQuota(data); ok {
			t.Errorf("parseQuota(%v) accepted", data)
		}
	}
}

func TestParseKeepsThePayloadAsItCame(t *testing.T) {
	payload := map[string]any{
		"provider": "p", "plan": "pro", "windows": []any{map[string]any{"label": "5h", "used": 12.5, "resetsAt": 99}},
	}

	got, ok := parseQuota(payload)
	if !ok || got.Windows[0] != (quotaWindow{Label: "5h", Used: 12.5, ResetsAt: 99}) {
		t.Fatalf("entry = %+v, %v", got, ok)
	}

	var relayed map[string]any

	err := json.Unmarshal(got.Raw(), &relayed)
	if err != nil || relayed["plan"] != "pro" {
		t.Errorf("raw = %s, %v; want the plan field kept for the frontend", got.Raw(), err)
	}
}
