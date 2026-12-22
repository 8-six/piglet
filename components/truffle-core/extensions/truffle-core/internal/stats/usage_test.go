package stats

import (
	"reflect"
	"testing"
)

func TestExtraUsage_GroupsByKind(t *testing.T) {
	t.Parallel()

	entries := []map[string]any{
		{keyType: "message"},
		usageEntry("subagent", map[string]any{
			keyInput: 100.0, keyOutput: 20.0, "totalTokens": 120.0, keyCost: map[string]any{"total": 0.01},
		}),
		usageEntry("summary", map[string]any{keyInput: 5.0, keyOutput: 5.0}),
		usageEntry("subagent", map[string]any{keyInput: 30.0, "cacheRead": 10.0, keyCost: map[string]any{"total": 0.02}}),
		usageEntry("", map[string]any{keyInput: 999.0}),
		{keyType: keyUsage, keyKind: "subagent"},
	}

	got := ExtraUsage(entries)
	want := []Extra{
		{Kind: "subagent", Calls: 3, Tokens: 160, Cost: 0.03},
		{Kind: "summary", Calls: 1, Tokens: 10},
	}

	if len(got) == len(want) {
		got[0].Cost = float64(int(got[0].Cost*1e6+0.5)) / 1e6
	}

	if !reflect.DeepEqual(got, want) {
		t.Errorf("ExtraUsage() = %+v, want %+v", got, want)
	}
}

func TestExtraUsage_IsNilWithoutUsageEntries(t *testing.T) {
	t.Parallel()

	if got := ExtraUsage([]map[string]any{{keyType: "message"}}); got != nil {
		t.Errorf("ExtraUsage() = %+v, want nil", got)
	}
}

// usageEntry is a "usage" session entry; an empty kind leaves the kind out.
func usageEntry(kind string, usage map[string]any) map[string]any {
	entry := map[string]any{keyType: keyUsage, keyUsage: usage}
	if kind != "" {
		entry[keyKind] = kind
	}

	return entry
}
