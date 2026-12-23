package pigopenrouter

import (
	"fmt"
	"testing"
)

func TestMerged_OursGoOverTheFiles(t *testing.T) {
	t.Parallel()

	got := merged(map[string]any{"zdr": false, "tee": true}, map[string]any{"zdr": true})
	if fmt.Sprint(got) != "map[tee:true zdr:true]" || len(merged(nil, got)) != len(got) {
		t.Errorf("merged() = %v", got)
	}
}

func TestOnlyOpenRouter(t *testing.T) {
	t.Parallel()

	models := []map[string]any{
		{"id": "a/b", "provider": providerID}, {"id": "c", "provider": providerID}, {"id": "c", "provider": "groq"},
	}
	if !onlyOpenRouter(models, "a/b") || onlyOpenRouter(models, "c") || onlyOpenRouter(models, "d") {
		t.Error("a request for another provider's model would get OpenRouter's rules")
	}
}
