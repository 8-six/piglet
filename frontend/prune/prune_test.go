package prune

import "testing"

func TestRestore_TargetsTheNewestThenTheClicked(t *testing.T) {
	restore := &Restore{Calls: []Call{{ID: "a", Turn: 1, Tool: "read"}, {ID: "b", Turn: 2, Tool: "bash"}}}
	restore.Open()

	if restore.Target() != "b" {
		t.Fatalf("newest target = %q", restore.Target())
	}

	restore.Click(1)

	if restore.Target() != "a" {
		t.Fatalf("clicked target = %q", restore.Target())
	}
}
