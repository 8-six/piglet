package chat

import "testing"

func TestTodoParams(t *testing.T) {
	tests := []struct {
		name  string
		todos []any
		want  string
	}{
		{name: "none in progress", todos: []any{map[string]any{"status": "completed"}}, want: "1/1"},
		{
			name:  "active form",
			todos: []any{map[string]any{"status": "in_progress", "content": "Fix", "activeForm": "Fixing"}},
			want:  "0/1 · Fixing",
		},
		{name: "missing text", todos: []any{map[string]any{"status": "in_progress"}}, want: "0/1"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := todoParams(tt.todos); got != tt.want {
				t.Errorf("todoParams = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFitIgnoresTrailingPadding(t *testing.T) {
	tests := []struct {
		name string
		row  string
		want string
	}{
		{name: "padding only", row: "abc      ", want: "abc  "},
		{name: "text overflows", row: "abcdefgh", want: "abcd…"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := fit(tt.row, 5); got != tt.want {
				t.Errorf("fit(%q) = %q, want %q", tt.row, got, tt.want)
			}
		})
	}
}
