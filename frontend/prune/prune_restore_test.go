package prune

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/dialog"
	"github.com/8-six/pig-crush/frontend/style"
)

func restoreFixture() Restore {
	return Restore{Calls: []Call{
		{ID: "old", Tool: "read", Target: "a.go", Kind: "superseded", Turn: 1, Tokens: 1200},
		{ID: "new", Tool: "bash", Kind: "duplicate", Turn: 3, Tokens: 40},
	}}
}

func TestRestoreListsTheNewestFirstAndTargetsTheFocus(t *testing.T) {
	r := restoreFixture()
	r.Open()

	block := r.Render(style.Palette{}, area(120, 40), -1)
	text := ansi.Strip(strings.Join(block.Lines, "\n"))

	newest, oldest := strings.Index(text, "turn 3 bash"), strings.Index(text, "turn 1 read a.go")
	if newest < 0 || oldest < 0 || newest > oldest {
		t.Fatalf("rows not newest first:\n%s", text)
	}

	for _, want := range []string{"1.2k", "superseded", "enter restore"} {
		if !strings.Contains(text, want) {
			t.Errorf("%q missing:\n%s", want, text)
		}
	}

	if r.Target() != "new" {
		t.Errorf("target = %q, want the newest", r.Target())
	}

	if block.List == nil || len(block.List.Rows) != 2 {
		t.Errorf("rows are not clickable: %+v", block.List)
	}
}

func TestRestoreWithNothingPrunedSaysSo(t *testing.T) {
	var r Restore

	block := r.Render(style.Palette{}, area(120, 40), -1)
	if text := ansi.Strip(strings.Join(block.Lines, "\n")); !strings.Contains(text, emptyRestore) || block.List != nil {
		t.Errorf("empty overlay:\n%s", text)
	}

	if r.Target() != "" {
		t.Errorf("target = %q, want none", r.Target())
	}
}

// area is a test pane width cells wide and rows tall, set at the left edge.
func area(w, h int) dialog.Area { return dialog.Area{W: w, Rows: h} }
