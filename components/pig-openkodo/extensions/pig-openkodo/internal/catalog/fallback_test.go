package catalog

import (
	"testing"
)

func TestClientFallback_SpeaksChatCompletions(t *testing.T) {
	t.Parallel()

	models := Client{Root: "https://h"}.Fallback()
	if len(models) == 0 {
		t.Fatal("no model")
	}

	for _, m := range models {
		if m["api"] != apiCompletions || m["baseUrl"] != "https://h/v1" || m["reasoning"] != any(true) {
			t.Errorf("model = %v", m)
		}
	}
}
