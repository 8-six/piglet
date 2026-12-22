package mcptools

import (
	"slices"
	"strings"
	"testing"
)

func TestFlattenRootCombinators_LeavesFlatSchemas(t *testing.T) {
	in := map[string]any{"type": "object", "properties": map[string]any{}}

	got, note := flattenRootCombinators(in)
	if note != "" || len(got) != 2 {
		t.Errorf("flat schema = %v, %q", got, note)
	}
}

func TestFlattenRootCombinators_MergesBranches(t *testing.T) {
	str := map[string]any{"type": "string"}
	branch := func(name string) map[string]any {
		return map[string]any{"properties": map[string]any{name: str}, "required": []any{name}}
	}
	schema := map[string]any{
		"type":     "object",
		"required": []string{"root"},
		"oneOf":    []any{branch("path"), map[string]any{"$ref": "#/$defs/url"}},
		"$defs":    map[string]any{"url": branch("url")},
	}

	got, note := flattenRootCombinators(schema)

	props, _ := got["properties"].(map[string]any)
	required, _ := got["required"].([]string)

	if got["oneOf"] != nil || len(props) != 2 || !slices.Equal(required, []string{"root"}) {
		t.Errorf("flat = %v", got)
	}

	if want := "Provide parameters for exactly one of: (path) or (url)."; !strings.HasSuffix(note, want) {
		t.Errorf("note = %q", note)
	}

	if schema["oneOf"] == nil {
		t.Error("the input schema was changed")
	}
}

func TestFlattenRootCombinators_AllOfKeepsRequired(t *testing.T) {
	schema := map[string]any{"allOf": []map[string]any{{"required": []any{"a"}}, {"required": []any{"a", "b"}}}}

	got, note := flattenRootCombinators(schema)
	required, _ := got["required"].([]string)

	if !slices.Equal(required, []string{"a", "b"}) || got["type"] != "object" || !strings.Contains(note, "allOf") {
		t.Errorf("flat = %v, %q", got, note)
	}
}

func TestCombinatorNote_NoNamedGroups(t *testing.T) {
	note := combinatorNote([]string{"anyOf"}, func(string) []any { return []any{true, map[string]any{}} })

	if !strings.Contains(note, "at least one of the documented parameter groups") {
		t.Errorf("note = %q", note)
	}
}
