package crushprovidersubq

import (
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestProviderIsSubQ(t *testing.T) {
	p := provider()

	want := map[string]any{ //nolint:gosec // apiKey is the name of a variable, not a key
		"name": "SubQ", "api": "openai-completions", "baseUrl": "https://api.subq.ai/v1",
		"apiKey": "SUBQ_API_KEY", "authHeader": true,
	}
	for key, value := range want {
		if p[key] != value {
			t.Errorf("%s = %v, want %v", key, p[key], value)
		}
	}

	if _, ok := p["refreshModels"].(sdk.ProviderRefreshModelsFunc); !ok {
		t.Errorf("refreshModels = %T, want a ProviderRefreshModelsFunc", p["refreshModels"])
	}

	if models, ok := p["models"].([]any); !ok || len(models) != 4 {
		t.Errorf("models = %v, want the 4 known ones", p["models"])
	}
}
