package bridge

import (
	"reflect"
	"testing"
)

func TestPiToolNameForTriesTheLowerCasedNameSecond(t *testing.T) {
	names := map[string]string{"Read": "read_special", "bash": "bash"}

	tests := []struct {
		in     string
		want   string
		wantOK bool
	}{
		{"Read", "read_special", true}, {"Bash", "bash", true}, {"BASH", "bash", true}, {"Glob", "", false},
	}

	for _, tt := range tests {
		got, ok := piToolNameFor(tt.in, names)
		if got != tt.want || ok != tt.wantOK {
			t.Errorf("piToolNameFor(%q) = %q, %t; want %q, %t", tt.in, got, ok, tt.want, tt.wantOK)
		}
	}
}

func TestMapToolArgsRenamesClaudeCodesParameters(t *testing.T) {
	tests := []struct {
		name string
		tool string
		in   map[string]any
		want map[string]any
	}{
		{"read", "Read", map[string]any{"file_path": "/a", "offset": 3}, map[string]any{"path": "/a", "offset": 3}},
		{
			"edit", "edit",
			map[string]any{"file_path": "/a", "old_string": "x", "new_string": "y"},
			map[string]any{"path": "/a", "oldText": "x", "newText": "y"},
		},
		{"a native key beats its alias", "write", map[string]any{
			"file_path": "/a", "path": "/b",
		}, map[string]any{"path": "/b"}},
		{"bash gets a timeout", "bash", map[string]any{"command": "ls"}, map[string]any{"command": "ls", "timeout": 120}},
		{"bash keeps its own", "Bash", map[string]any{"timeout": 5}, map[string]any{"timeout": 5}},
		{"unknown tools pass through", "grep", map[string]any{"file_path": "/a"}, map[string]any{"file_path": "/a"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := mapToolArgs(tt.tool, tt.in); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("mapToolArgs(%q, %v) = %v, want %v", tt.tool, tt.in, got, tt.want)
			}
		})
	}
}

func TestMapToolArgsFirstSortedAliasWins(t *testing.T) {
	got := mapToolArgs("edit", map[string]any{"old_string": "first", "old_text": "second"})
	if got["oldText"] != "first" {
		t.Errorf("oldText = %v; old_string sorts before old_text, so old_text must not replace it", got["oldText"])
	}
}
