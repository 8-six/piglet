package crush

import (
	"encoding/json"
	"testing"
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
