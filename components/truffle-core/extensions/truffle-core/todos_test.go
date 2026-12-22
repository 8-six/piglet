package trufflecore

import (
	"slices"
	"strings"
	"testing"
)

func TestTodoRows_DrawsEachStatus(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name  string
		todos []todoItem
		want  []string
	}{
		{name: "empty", want: []string{"No to-dos yet."}},
		{
			name: "statuses",
			todos: []todoItem{
				{Content: "Read the spec", Status: "completed"},
				{Content: "Write the parser", Status: "in_progress", ActiveForm: "Writing the parser"},
				{Content: "Ship it", Status: "pending"},
			},
			want: []string{"✓ Read the spec", "⋯ Writing the parser", "○ Ship it"},
		},
		{
			name:  "in progress without an active form",
			todos: []todoItem{{Content: "Fix the bug", Status: "in_progress"}},
			want:  []string{"⋯ Fix the bug"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if got := todoRows(nil, tt.todos); !slices.Equal(got, tt.want) {
				t.Errorf("todoRows() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestTodoRows_CutsLongItems(t *testing.T) {
	t.Parallel()

	rows := todoRows(nil, []todoItem{{Content: strings.Repeat("x", screenWidth*2), Status: "pending"}})
	if got := len([]rune(rows[0])); got != screenWidth {
		t.Errorf("row width = %d, want %d", got, screenWidth)
	}
}
