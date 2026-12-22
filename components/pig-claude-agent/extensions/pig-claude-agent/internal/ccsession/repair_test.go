package ccsession

import (
	"slices"
	"testing"
)

func use(id string) ToolUseBlock { return ToolUseBlock{Type: "tool_use", ID: id} }

func result(id string) ToolResultBlock { return ToolResultBlock{Type: "tool_result", ToolUseID: id} }

func TestRepairWithOrigin_SynthesisesMissingResults(t *testing.T) {
	out, origin := RepairWithOrigin([]Message{
		{Role: "assistant", Content: []Block{use("a"), use("b")}},
		{Role: "user", Content: "go on"},
		{Role: "assistant", Content: []Block{use("c")}},
	})

	if want := []int{0, 1, 2, -1}; !slices.Equal(origin, want) {
		t.Fatalf("origin = %v", origin)
	}

	blocks, _ := out[1].Content.([]Block)
	if len(blocks) != 3 {
		t.Fatalf("user blocks = %#v", blocks)
	}

	first, _ := blocks[0].(ToolResultBlock)
	if first.ToolUseID != "a" || !first.IsError || first.Content != noResultText {
		t.Errorf("synthetic = %#v", first)
	}

	last, _ := out[3].Content.([]Block)
	if len(last) != 1 || out[3].Role != "user" {
		t.Errorf("trailing results = %#v", out[3])
	}
}

func TestRepairWithOrigin_DropsOrphanedResults(t *testing.T) {
	out, origin := RepairWithOrigin([]Message{{Role: "user", Content: []Block{result("x")}}})
	if len(out) != 1 || origin[0] != -1 {
		t.Fatalf("leading orphan = %#v, %v", out, origin)
	}

	out, origin = RepairWithOrigin([]Message{
		{Role: "user", Content: "hi"},
		{Role: "user", Content: []Block{result("x"), RawBlock(`{"type":"tool_result","tool_use_id":"y"}`)}},
	})
	if len(out) != 1 || !slices.Equal(origin, []int{0}) {
		t.Errorf("later orphans = %#v, %v", out, origin)
	}
}

func TestRepairWithOrigin_IsIdempotent(t *testing.T) {
	once, _ := RepairWithOrigin([]Message{
		{Role: "assistant", Content: []Block{use("a")}},
		{Role: "user", Content: []Block{RawBlock(`{"type":"tool_result","tool_use_id":"a"}`)}},
	})
	twice, origin := RepairWithOrigin(once)

	if len(once) != 2 || len(twice) != 2 || !slices.Equal(origin, []int{0, 1}) {
		t.Errorf("twice = %#v, %v", twice, origin)
	}
}
