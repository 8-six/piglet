package modelpolicy

import (
	"encoding/json"
	"slices"
	"testing"
)

func ids(models []map[string]any) []string {
	out := make([]string, len(models))
	for i, m := range models {
		out[i], _ = m["id"].(string)
	}

	return out
}

func TestPendingEntries_LeaveWithTheCatalog(t *testing.T) {
	var shipped []map[string]any

	err := json.Unmarshal(catalogJSON, &shipped)
	if err != nil {
		t.Fatal(err)
	}

	for _, id := range ids(pendingEntries()) {
		if slices.Contains(ids(shipped), id) {
			t.Errorf("%s is in the catalog now; drop it from pending.json", id)
		}
	}

	if got, want := len(Catalog()), len(shipped)+len(pendingEntries()); got != want {
		t.Errorf("Catalog has %d entries, want %d", got, want)
	}
}

func TestBuildModels_OrdersAndProjects(t *testing.T) {
	in := []map[string]any{
		{"id": "claude-haiku-4-5", "contextWindow": 200000.0},
		{"id": "claude-opus-4-6", "input": []any{"text"}, "secret": 1},
		{"id": "claude-opus-4-6-20251101"},
		{"id": "claude-next-1"},
		{"id": "claude-opus-4-8"},
		{"id": "claude-fable-5"},
		{"name": "no id"},
	}
	out := BuildModels(in)
	want := []string{"claude-fable-5", "claude-opus-4-8", "claude-opus-4-6", "claude-haiku-4-5", "claude-next-1"}

	if got := ids(out); !slices.Equal(got, want) {
		t.Fatalf("ids = %v", got)
	}

	if out[2]["provider"] != "claude" || out[2]["secret"] != nil || out[3]["contextWindow"] != 200000 {
		t.Errorf("projection = %v, %v", out[2], out[3])
	}

	out[2]["input"].([]any)[0] = "changed" //nolint:forcetypeassert // the test built it

	if in[1]["input"].([]any)[0] != "text" { //nolint:forcetypeassert // the test built it
		t.Error("the result shares a slice with the input")
	}
}

func TestResolveClaudeCodeRuntimeModel_LongContext(t *testing.T) {
	tests := []struct {
		id     string
		s      LongContextSettings
		window int
	}{
		{"claude-opus-4-8", LongContextSettings{Plan: "pro"}, oneMContext},
		{"claude-opus-4-8", LongContextSettings{ForceTwoHundredK: []string{"claude-opus-4-8"}}, twoHundredKContext},
		{"claude-opus-4-6", LongContextSettings{Plan: "pro"}, twoHundredKContext},
		{"claude-opus-4-6", LongContextSettings{Plan: "max"}, oneMContext},
		{"claude-sonnet-4-6", LongContextSettings{Plan: "max"}, twoHundredKContext},
		{"claude-sonnet-4-6", LongContextSettings{LongContextExtraUsage: true}, oneMContext},
		{"claude-unknown-1", LongContextSettings{Plan: "max"}, twoHundredKContext},
	}
	for _, tt := range tests {
		got := ResolveClaudeCodeRuntimeModel(tt.id, tt.s)
		want := tt.id

		if tt.window == oneMContext {
			want += "[1m]"
		}

		if got.ContextWindow != tt.window || got.CLIModelID != want || ClaudeCodeModelID(tt.id, tt.s) != want {
			t.Errorf("%s %+v = %+v", tt.id, tt.s, got)
		}
	}
}

func TestApplyLongContext_LabelsOnceWithoutMutating(t *testing.T) {
	in := []map[string]any{
		{"id": "claude-opus-4-8", "name": "Opus"},
		{"id": "claude-opus-4-7", "name": "Opus 1M"},
		{"id": "claude-haiku-4-5", "name": "Haiku"},
	}
	out := ApplyLongContext(in, LongContextSettings{})

	for i, want := range []string{"Opus 1M", "Opus 1M", "Haiku"} {
		if out[i]["name"] != want {
			t.Errorf("name %d = %v", i, out[i]["name"])
		}
	}

	if in[0]["name"] != "Opus" || in[0]["contextWindow"] != nil {
		t.Errorf("input mutated: %v", in[0])
	}
}
