package crushprovidersubq

import (
	"testing"
	"time"
)

func TestCatalogKeepsKnownFamiliesThatAreLive(t *testing.T) {
	now := time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC)
	list := []model{
		{ID: "subq-savant-1.4", Name: "SubQ Savant 1.4"},
		{ID: "subq-snap-1.3"},
		{ID: "subq-snap-1.2", Name: "shut down on 2026-12-04"},
		{ID: "subq-other-9", Name: "unknown family"},
	}

	got := catalog(list, now)
	if len(got) != 2 {
		t.Fatalf("catalog = %v, want savant 1.4 and snap 1.3", got)
	}

	if got[0]["id"] != "subq-savant-1.4" || got[0]["type"] != "chat" || got[0]["api"] != "openai-completions" {
		t.Errorf("savant = %v", got[0])
	}

	if got[1]["type"] != "classifier" || got[1]["api"] != "typesafe-system-one" || got[1]["name"] != "subq-snap-1.3" {
		t.Errorf("snap = %v, want a classifier named by its ID", got[1])
	}

	if live := catalog(list[2:3], time.Date(2026, 12, 3, 0, 0, 0, 0, time.UTC)); len(live) != 1 {
		t.Errorf("before its shutdown snap 1.2 = %v, want kept", live)
	}
}

func TestSavantNeverTurnsReasoningOff(t *testing.T) {
	levels := savant("x", "X").ThinkingLevelMap

	if v, ok := levels["off"]; !ok || v != nil {
		t.Errorf("off = %v, want removed (nil)", v)
	}

	runs := map[string]string{
		"minimal": "low", "low": "low", "medium": "high", "high": "high", "xhigh": "max", "max": "max",
	}
	for level, effort := range runs {
		if v := levels[level]; v == nil || *v != effort {
			t.Errorf("%s maps to %v, want %q", level, v, effort)
		}
	}
}

func TestDefinitionObjectLeavesOutUnusedFields(t *testing.T) {
	obj := snap("s", "S").object()

	for _, key := range []string{"reasoning", "thinkingLevelMap", "maxTokens", "compat"} {
		if _, ok := obj[key]; ok {
			t.Errorf("snap has %s, want it left out", key)
		}
	}

	if obj["contextWindow"] != float64(snapContext) {
		t.Errorf("contextWindow = %v", obj["contextWindow"])
	}

	nulls, ok := savant("x", "X").object()["thinkingLevelMap"].(map[string]any)
	if v, present := nulls["off"]; !ok || !present || v != nil {
		t.Errorf("thinkingLevelMap off = %v, want an explicit null", nulls["off"])
	}
}
