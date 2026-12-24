package pigopenrouter

import (
	"errors"
	"fmt"
	"maps"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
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

	want := map[string]any{"block": true, "reason": "why"}
	if got := block(providerID, "why"); !maps.Equal(got, want) {
		t.Errorf("block() = %v", got)
	}

	if got := block(nil, "why"); !maps.Equal(got, map[string]any{"block": true}) {
		t.Errorf("plain PiG would send %v", got)
	}
}

func TestFieldsFor_TheImagesAPITakesFewerRules(t *testing.T) {
	t.Parallel()

	rule := routing.Rule{ZDR: new(true), Quantizations: []string{"fp8"}}
	chat, image := map[string]any{"messages": nil}, map[string]any{"prompt": "a cat"}

	got, err := fieldsFor(chat, &rule)
	if err != nil || len(got) != 2 {
		t.Errorf("chat: %v, %v", got, err)
	}

	got, err = fieldsFor(image, &rule)
	if err != nil || !maps.Equal(got, map[string]any{"zdr": true}) {
		t.Errorf("image: %v, %v", got, err)
	}

	_, err = fieldsFor(nil, &rule)
	if err == nil {
		t.Error("a payload without a place for the rules is sent without them")
	}

	rule.TEE = new(true)

	_, err = fieldsFor(image, &rule)
	if !errors.Is(err, routing.ErrImages) {
		t.Errorf("a rule on who sees the prompt is dropped: %v", err)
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
