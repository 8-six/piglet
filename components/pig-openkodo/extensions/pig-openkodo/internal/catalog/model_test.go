package catalog

import (
	"slices"
	"testing"
)

func TestClientModel_MapsEffortsPricesAndInput(t *testing.T) {
	t.Parallel()

	model, ok := Client{Root: "https://h"}.model(map[string]any{
		"code": "deepseek-x", "provider": "deepseek", "reasoning_efforts": []any{"none", "high"},
		"architecture":                     map[string]any{"input_modalities": []any{"image"}},
		"input_price_micros_per_mtok":      "2000000",
		"high_rate_threshold_tokens":       100.0,
		"high_input_price_micros_per_mtok": 4e6,
	})
	if !ok {
		t.Fatal("refused")
	}

	levels, _ := model["thinkingLevelMap"].(map[string]any)
	if levels["off"] != "none" || levels["high"] != "high" || levels["low"] != nil {
		t.Errorf("levels = %v", levels)
	}

	prices, _ := model["cost"].(map[string]any)
	tiers, _ := prices["tiers"].([]any)

	accepted, _ := model["input"].([]any)
	if prices["input"] != 2.0 || len(tiers) != 1 || !slices.Equal(accepted, []any{"text", "image"}) {
		t.Errorf("model = %v", model)
	}

	options, _ := model["compat"].(map[string]any)
	if options["thinkingFormat"] != "deepseek" || model["contextWindow"] != defaultContext {
		t.Errorf("model = %v", model)
	}
}

func TestLevels_MessagesModelsCanTurnThinkingOff(t *testing.T) {
	t.Parallel()

	if _, ok := levels(apiMessages, []string{"low"})["off"]; ok {
		t.Error("off was set")
	}

	if off, ok := levels(apiCompletions, []string{"low"})["off"]; !ok || off != nil {
		t.Errorf("off = %v", off)
	}
}
