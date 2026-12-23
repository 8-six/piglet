package pigopenrouter

import (
	"fmt"
	"maps"
	"os"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestMerged_OursGoOverTheFiles(t *testing.T) {
	t.Parallel()

	got := merged(map[string]any{"zdr": false, "tee": true}, map[string]any{"zdr": true})
	if fmt.Sprint(got) != "map[tee:true zdr:true]" || len(merged(nil, got)) != len(got) {
		t.Errorf("merged() = %v", got)
	}
}

func TestBlock_KeepsThePathFromPlainPiG(t *testing.T) {
	t.Parallel()

	err := os.ErrPermission

	want := map[string]any{"block": true, "reason": blockedText(err)}
	if got := block(providerID, err); !maps.Equal(got, want) {
		t.Errorf("block() = %v", got)
	}

	if got := block(nil, err); !maps.Equal(got, map[string]any{"block": true}) {
		t.Errorf("plain PiG would send %v", got)
	}
}

func TestToOpenRouter_TrustsTheProviderOfTheEvent(t *testing.T) {
	t.Parallel()

	var none sdk.Context // a guess would ask it

	if !toOpenRouter(none, providerID, "shared") || toOpenRouter(none, "groq", "shared") {
		t.Error("the rules follow the model's id, not the provider")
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
