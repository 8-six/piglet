package bridge

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
)

func TestEffortForReasoning_FollowsTheModelMap(t *testing.T) {
	model := map[string]any{
		"reasoning": true, "thinkingLevelMap": map[string]any{"low": "max", "high": nil, "medium": "bogus"},
	}

	for level, want := range map[string]string{
		"": "", "minimal": "low", "low": "max", "high": "", "medium": "", "xhigh": "max", "odd": "",
	} {
		if got := effortForReasoning(model, level); got != want {
			t.Errorf("effort(%q) = %q, want %q", level, got, want)
		}
	}
}

func TestThinkingDisabledForReasoning_OnlyWhenOffIsAllowed(t *testing.T) {
	levels := func(off any) map[string]any {
		return map[string]any{"reasoning": true, "thinkingLevelMap": map[string]any{"off": off}}
	}

	for _, tt := range []struct {
		model     map[string]any
		reasoning any
		want      bool
	}{
		{map[string]any{"reasoning": true}, nil, true},
		{map[string]any{"reasoning": true}, "high", false},
		{map[string]any{}, nil, false},
		{levels(nil), nil, false},
		{levels("disabled"), nil, true},
	} {
		if got := thinkingDisabledForReasoning(tt.model, tt.reasoning); got != tt.want {
			t.Errorf("disabled(%v, %v) = %v", tt.model, tt.reasoning, got)
		}
	}
}

func TestBridge_SettingsCarryFastModeAndTTL(t *testing.T) {
	ttl, bad := "1h", "2h"
	b := New(Deps{AgentDir: t.TempDir(), Config: config.Config{Provider: &config.ProviderConfig{PromptCacheTTL: &ttl}}})
	b.SetFastMode(true)

	settings := map[string]any{}
	b.applyFastMode(settings)
	b.applyPromptCacheTTL(settings)

	if settings["fastMode"] == nil || settings["promptCacheTtl"] != "1h" || !b.FastMode() {
		t.Errorf("settings = %v", settings)
	}

	if PromptCacheTTL(nil) != "" || PromptCacheTTL(&config.ProviderConfig{PromptCacheTTL: &bad}) != "" {
		t.Error("an unknown TTL passed")
	}
}
