package permission

import (
	"slices"
	"strings"
	"testing"
)

func TestTitle_ChoicesAndControlEscaping(t *testing.T) {
	wantChoices := []string{AllowOnce, AllowSession, DenyCall, DenyReason}
	if !slices.Equal(Choices, wantChoices) {
		t.Fatalf("Choices = %v; want %v", Choices, wantChoices)
	}

	title := Title(toolBash, "echo \x1b[2J\u0085", "bash rm *")
	for _, want := range []string{"^[[2J", `\u0085`, "rule bash rm *"} {
		if !strings.Contains(title, want) {
			t.Fatalf("Title = %q; missing %q", title, want)
		}
	}

	if got := Title("todo", "", "todo"); !strings.Contains(got, "(no arguments)") {
		t.Fatalf("empty subject title = %q", got)
	}
}
