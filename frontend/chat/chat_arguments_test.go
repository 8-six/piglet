package chat

import (
	"reflect"
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func TestArgumentRows(t *testing.T) {
	paint := func(_ style.Token, text string) string { return text }

	tests := []struct {
		name  string
		tool  string
		args  map[string]any
		width int
		want  []string
	}{
		{
			name: "nested map", args: map[string]any{"outer": map[string]any{"b": true, "a": 2}}, width: 80,
			want: []string{"└─ outer", "   ├─ a: 2", "   └─ b: true"},
		},
		{
			name: "array of objects", width: 80,
			args: map[string]any{"items": []any{map[string]any{"name": "one"}, map[string]any{"name": "two"}, false}},
			want: []string{"└─ items", "   ├─ 1", "   │  └─ name: one", "   ├─ 2", "   │  └─ name: two", "   └─ 3: false"},
		},
		{
			name: "long string", args: map[string]any{"text": "abcdefghijklmnopqrstuvwxyz"}, width: 16,
			want: []string{"└─ text: abcdef…"},
		},
		{
			name: "multiline", args: map[string]any{"text": "first\nsecond\nthird"}, width: 80,
			want: []string{"└─ text: first", "   … (2 more lines)"},
		},
		{
			name: "empty values", width: 80,
			args: map[string]any{
				"nil": nil, "empty": "", "array": []any{}, "map": map[string]any{}, "false": false, "zero": 0,
			},
			want: []string{"├─ false: false", "└─ zero: 0"},
		},
		{
			name: "wide", args: map[string]any{"\u5b57": "\u754c\u754c\u754c\u754c"}, width: 10,
			want: []string{"└─ \u5b57: \u754c…"},
		},
		{
			name: "ask at width 40", tool: "ask", width: 40,
			args: map[string]any{"questions": []any{map[string]any{
				"header": "Test", "question": "Is the ask tool working?",
				"options": []any{
					map[string]any{"label": "Yes (Recommended)", "description": "The question appeared correctly."},
					map[string]any{
						"label": "No", "description": "Something is wrong with its display.", "preview": "Example",
					},
				},
			}}},
			want: []string{
				"└─ questions", "   └─ 1", "      ├─ header: Test", "      ├─ question: Is the ask tool work…",
				"      └─ options", "         ├─ 1", "         │  ├─ label: Yes (Recommended)",
				"         │  └─ description: The questio…", "         └─ 2", "            ├─ label: No",
				"            ├─ description: Something i…", "            └─ preview: Example",
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := argumentRows(tt.tool, tt.args, tt.width, paint)
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("rows = %#v, want %#v", got, tt.want)
			}

			for _, row := range got {
				if ansi.StringWidth(row) > tt.width {
					t.Errorf("row exceeds width %d: %q", tt.width, row)
				}
			}
		})
	}
}

func TestToolArgumentVisibility(t *testing.T) {
	card := fe.ToolCard{
		Name: "ask", Status: fe.ToolDone,
		Arguments: map[string]any{"questions": []any{map[string]any{"question": "Ready?"}}},
	}

	for _, full := range []bool{false, true} {
		var c Chat
		c.SetLook(Look{Full: full})

		rows := strings.Join(c.toolLines("ask", card, 80), "\n")
		if strings.Contains(rows, "question: Ready?") != full {
			t.Errorf("full = %v: %q", full, rows)
		}

		if strings.Contains(rows, "map[") {
			t.Errorf("raw arguments: %q", rows)
		}
	}
}

func TestArgumentRowsHandlesCycles(t *testing.T) {
	var cyclic any

	cyclic = &cyclic
	args := map[string]any{"cycle": cyclic, "ok": true}

	paint := func(_ style.Token, text string) string { return text }
	if got := argumentRows("", args, 40, paint); !reflect.DeepEqual(got, []string{"└─ ok: true"}) {
		t.Errorf("rows = %q", got)
	}
}
