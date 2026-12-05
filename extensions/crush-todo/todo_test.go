package crushtodo

import (
	"slices"
	"strings"
	"testing"
)

func args(items ...map[string]any) map[string]any {
	raw := make([]any, len(items))
	for i, it := range items {
		raw[i] = it
	}

	return map[string]any{"todos": raw}
}

func entry(content, status string) map[string]any {
	return map[string]any{"content": content, "status": status, "activeForm": content + "ing"}
}

func TestParse(t *testing.T) {
	tests := []struct {
		name    string
		args    map[string]any
		wantErr string
		items   int
	}{
		{"ok", args(entry("a", pending), entry("b", inProgress), entry("c", completed)), "", 3},
		{"empty list clears", args(), "", 0},
		{"missing list", map[string]any{}, "must be a list", 0},
		{"blank content", args(entry(" ", pending)), "content is empty", 0},
		{"bad status", args(entry("a", "doing")), `status is "doing"`, 0},
		{"two in progress", args(entry("a", inProgress), entry("b", inProgress)), "2 items are in_progress", 0},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := parse(tt.args)

			msg := ""
			if err != nil {
				msg = err.Error()
			}

			if (tt.wantErr == "") != (err == nil) || !strings.Contains(msg, tt.wantErr) {
				t.Fatalf("error = %q, want it to contain %q", msg, tt.wantErr)
			}

			if len(got.Items) != tt.items {
				t.Errorf("items = %d, want %d", len(got.Items), tt.items)
			}
		})
	}
}

func TestFromEntriesTakesTheLastGoodWrite(t *testing.T) {
	result := func(name string, isError bool, todos any) map[string]any {
		return map[string]any{"message": map[string]any{
			"role": "toolResult", "toolName": name, "isError": isError,
			"details": map[string]any{"todos": todos},
		}}
	}

	one := []any{map[string]any{"content": "a", "status": pending}}
	two := []any{map[string]any{"content": "a", "status": completed}, map[string]any{"content": "b", "status": pending}}

	tests := []struct {
		name    string
		entries []map[string]any
		want    []string
	}{
		{"none", nil, nil},
		{"last wins", []map[string]any{result(toolName, false, one), result(toolName, false, two)}, []string{"a", "b"}},
		{"errors skipped", []map[string]any{result(toolName, false, one), result(toolName, true, two)}, []string{"a"}},
		{"other tools skipped", []map[string]any{result(toolName, false, one), result("bash", false, two)}, []string{"a"}},
		{"cleared", []map[string]any{result(toolName, false, one), result(toolName, false, nil)}, nil},
		{"not a message", []map[string]any{{"type": "label"}, result(toolName, false, one)}, []string{"a"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var got []string
			for _, it := range fromEntries(tt.entries).Items {
				got = append(got, it.Content)
			}

			if !slices.Equal(got, tt.want) {
				t.Errorf("items = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestPill(t *testing.T) {
	l := list{Items: []item{
		{Content: "Plan", Status: completed},
		{Content: "Write tests", Status: inProgress, ActiveForm: "Writing tests"},
		{Content: "Ship", Status: pending},
	}}

	tests := []struct {
		name  string
		list  list
		width int
		want  string
	}{
		{"current task", l, 60, "To-Do 1/3  → Writing tests"},
		{"cut task", l, 25, "To-Do 1/3  → Writing tes…"},
		{"no room", l, 16, "To-Do 1/3"},
		{"nothing in progress", list{Items: []item{{Content: "a", Status: pending}}}, 60, "To-Do 0/1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := pill(nil, tt.list, tt.width); got != tt.want {
				t.Errorf("pill = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOpenAndSummary(t *testing.T) {
	done := list{Items: []item{{Content: "a", Status: completed}}}
	if done.open() {
		t.Error("a list of finished items is not open")
	}

	if !(list{Items: []item{{Content: "a", Status: pending}}}).open() {
		t.Error("a pending item keeps the list open")
	}

	mixed := list{Items: []item{{Content: "a", Status: completed}, {Content: "b", Status: inProgress}}}

	want := "To-do list updated (1/2 done):\n✓ a\n→ b"
	if got := mixed.summary(); got != want {
		t.Errorf("summary = %q, want %q", got, want)
	}

	if got := (list{}).summary(); got != "To-do list cleared." {
		t.Errorf("empty summary = %q", got)
	}
}

func TestScreen(t *testing.T) {
	l := list{Items: []item{{Content: "a", Status: completed}, {Content: "b", Status: inProgress, ActiveForm: "Doing b"}}}
	text := strings.Join(screen(nil, l, 40), "\n")

	for _, want := range []string{"To-do ╱", "1 of 2 done", "✓ a", "→ Doing b"} {
		if !strings.Contains(text, want) {
			t.Errorf("screen lacks %q:\n%s", want, text)
		}
	}
}
