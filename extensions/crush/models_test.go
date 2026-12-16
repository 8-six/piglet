package crush

import (
	"encoding/json"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestEntryOf(t *testing.T) {
	tests := []struct {
		name  string
		model map[string]any
		want  modelEntry
		ok    bool
	}{
		{
			name: "full",
			model: map[string]any{
				"provider": "anthropic", "id": "opus", "name": "Opus", "contextWindow": float64(272000), "reasoning": true,
			},
			want: modelEntry{Provider: "anthropic", ID: "opus", Name: "Opus", ContextWindow: 272000, Reasoning: true}, ok: true,
		},
		{
			name: "no name", model: map[string]any{"provider": "p", "id": "m"},
			want: modelEntry{Provider: "p", ID: "m"}, ok: true,
		},
		{name: "no provider", model: map[string]any{"id": "m"}, want: modelEntry{ID: "m"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, ok := entryOf(tt.model)
			if got != tt.want || ok != tt.ok {
				t.Errorf("entryOf = %+v, %v; want %+v, %v", got, ok, tt.want, tt.ok)
			}
		})
	}
}

// The frontend's models.List decodes this exact text (frontend/sidebar TestLiveDecodesModels).
func TestModelFileJSONFormat(t *testing.T) {
	want := `{"current":"anthropic/opus","thinking":"high","levels":["off","high"],` +
		`"available":[{"provider":"anthropic","id":"opus","name":"Opus","reasoning":true}],"pinned":["anthropic/opus"]}`

	data, err := json.Marshal(modelFile{
		Current: "anthropic/opus", Thinking: "high", Levels: []string{"off", "high"},
		Available: []modelEntry{{Provider: "anthropic", ID: "opus", Name: "Opus", Reasoning: true}},
		Pinned:    []string{"anthropic/opus"},
	})
	if err != nil || string(data) != want {
		t.Errorf("json = %s, %v; want %s", data, err, want)
	}
}

// PiG builds a new extension instance for each session; the next session reuses the model list of the process cache
// instead of asking the registry again.
func TestSessionReusesTheModelListFromTheLastSession(t *testing.T) {
	dir := t.TempDir()

	info, err := json.Marshal(map[string]string{"agentDir": dir})
	if err != nil {
		t.Fatal(err)
	}

	t.Setenv("PIG_EXT_HOST_INFO", string(info))

	serve := func() *hosttest.Host {
		opts := hosttest.Options{State: map[string]any{
			"session": map[string]any{"sessionId": "s1", "sessionFile": sessionFile},
			"model":   map[string]any{"id": "opus", "name": "Opus", "provider": "anthropic", "contextWindow": 4000},
		}}
		h := hosttest.ServeWith(t, Extension(), opts)

		if res := h.Event(sdk.EventSessionStart, map[string]any{"reason": "startup"}); res.Error != nil {
			t.Fatalf("session start: %s", res.Error.Message)
		}

		return h
	}

	if first := serve(); len(first.Called("getModelRegistryState")) == 0 {
		t.Fatal("the first session did not ask the registry")
	}

	if second := serve(); len(second.Called("getModelRegistryState")) != 0 {
		t.Errorf("the second session asked the registry again: %v", second.Called("getModelRegistryState"))
	}
}

func TestDefaultModelSettings(t *testing.T) {
	tests := []struct{ provider, model, want string }{
		{"openai", "gpt", "openai/gpt"}, {"", "gpt", ""}, {"openai", "", ""},
	}

	for _, tt := range tests {
		if got := defaultModel(map[string]any{"defaultProvider": tt.provider, "defaultModel": tt.model}); got != tt.want {
			t.Errorf("default = %q, want %q", got, tt.want)
		}
	}
}
