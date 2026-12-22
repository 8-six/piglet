package bridge

import "testing"

func TestMapStopReason_UsesPiNames(t *testing.T) {
	for in, want := range map[string]string{"tool_use": "toolUse", "max_tokens": "length", "end_turn": "stop"} {
		if got := mapStopReason(in); got != want {
			t.Errorf("mapStopReason(%q) = %q", in, got)
		}
	}
}

func TestParsePartialJSON_NilUntilComplete(t *testing.T) {
	if parsePartialJSON("") != nil || parsePartialJSON(`{"a":`) != nil || parsePartialJSON(`{"a":1}`)["a"] != 1.0 {
		t.Error("partial JSON parsed wrongly")
	}
}

func TestDeepCopy_SharesNothing(t *testing.T) {
	in := map[string]any{"a": []any{map[string]any{"b": 1}}}
	out := obj(deepCopy(in))
	obj(list(out["a"])[0])["b"] = 2

	if obj(list(in["a"])[0])["b"] != 1 {
		t.Error("the copy shares a map")
	}
}
