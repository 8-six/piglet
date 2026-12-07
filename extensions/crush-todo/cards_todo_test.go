package crushtodo

import (
	"slices"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
)

func TestTodoBodyOrdersByStatus(t *testing.T) {
	args := map[string]any{"todos": []any{
		map[string]any{"content": "later", "status": "pending"},
		map[string]any{"content": "now", "status": "in_progress", "activeForm": "Doing now"},
		map[string]any{"content": "done", "status": "completed"},
	}}

	got := todoBody(nil, args, cards.Result{})
	want := []string{"✓ done", "→ Doing now", "• later"}

	if !slices.Equal(got, want) {
		t.Errorf("rows = %q, want %q", got, want)
	}
}

func TestTodoBodyFallsBackToTheOutput(t *testing.T) {
	got := todoBody(nil, map[string]any{"todos": "bad"}, cards.Result{Text: "list saved"})
	if !slices.Equal(got, []string{"list saved"}) {
		t.Errorf("rows = %q", got)
	}

	got = todoBody(nil, map[string]any{"todos": []any{"junk"}}, cards.Result{})
	if !slices.Equal(got, []string{"No output"}) {
		t.Errorf("rows = %q", got)
	}
}

func TestTodoBodyKeepsTheOrderInsideAStatus(t *testing.T) {
	args := map[string]any{"todos": []any{
		map[string]any{"content": "b", "status": "pending"},
		map[string]any{"content": "a", "status": "pending"},
	}}

	if got := todoBody(nil, args, cards.Result{}); !slices.Equal(got, []string{"• b", "• a"}) {
		t.Errorf("rows = %q", got)
	}
}
