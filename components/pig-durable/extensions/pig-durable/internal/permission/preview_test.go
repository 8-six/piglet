package permission

import (
	"strings"
	"testing"
)

func TestPreview_ShowsWhatChanges(t *testing.T) {
	edit := func(before, after string) map[string]any { return map[string]any{"oldText": before, "newText": after} }

	for name, tt := range map[string]struct {
		tool  string
		input map[string]any
		want  string
	}{
		"edit":     {"edit", edit("a\n\tb\nc", "a\nB\nc"), "  a\n-     b\n+ B\n  c"},
		"insert":   {"edit", edit("a\n", "a\nb\n"), "  a\n+ b"},
		"repeated": {"edit", edit("x", "x\nx"), "  x\n+ x"},
		"several": {
			"edit",
			map[string]any{"path": "f", "edits": []any{edit("a", "b"), edit("c", "")}},
			"@@ edit 1 of 2\n- a\n+ b\n@@ edit 2 of 2\n- c",
		},
		"claude names": {"multiedit", map[string]any{"old_string": "a", "new_string": "b"}, "- a\n+ b"},
		"write":        {"write", map[string]any{"content": "a\n\x1b[2Jb\n"}, "1  a\n2  ^[[2Jb"},
		"empty write":  {"write", map[string]any{"content": ""}, ""},
		"bash":         {"bash", map[string]any{"command": "ls"}, ""},
	} {
		if got := Preview(tt.tool, tt.input); got != tt.want {
			t.Errorf("%s = %q, want %q", name, got, tt.want)
		}
	}
}

func TestPreview_CountsTheLinesItLeavesOut(t *testing.T) {
	got := strings.Split(Preview("write", map[string]any{"content": strings.Repeat("x\n", maxPreviewLines+5)}), "\n")

	if len(got) != maxPreviewLines+1 || got[maxPreviewLines] != "… 5 more lines are not shown" {
		t.Errorf("%d lines, last %q", len(got), got[len(got)-1])
	}
}
