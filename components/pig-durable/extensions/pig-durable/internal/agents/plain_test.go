package agents

import (
	"slices"
	"testing"
)

func TestProgressRows_Plain(t *testing.T) {
	got := plainRows([]string{"## Result", "it is **done** in `main.go`", "```go", "a := **b", "```"})
	if want := []string{"Result", "it is done in main.go", "a := **b"}; !slices.Equal(got, want) {
		t.Fatalf("rows = %q", got)
	}
}

func TestStateRow_ShortensTheProgress(t *testing.T) {
	const id = "explore-MQM3QE6WT4TCZOQT-1 (explore) "

	for line, want := range map[string]string{
		id + "running · 1 turn(s) · 23.6k tokens · 1m5s": "explore-MQM3…-1 · 1 turn · 23.6k tokens · 1m 5s",
		id + "queued · 0 turn(s) · 0 tokens · 0s":        "explore-MQM3…-1 · queued · 0 turns · 0 tokens · <1s",
		"starting": "starting",
	} {
		if got := stateRow(line); got != want {
			t.Errorf("row = %q, want %q", got, want)
		}
	}
}

func TestTook_Formats(t *testing.T) {
	for seconds, want := range map[int]string{0: "<1s", 12: "12s", 125: "2m 5s"} {
		if got := took(seconds); got != want {
			t.Errorf("took(%d) = %q", seconds, got)
		}
	}
}

func TestList_Row(t *testing.T) {
	got := listRow("- explore-MQM3QE6WT4TCZOQT-1 (explore) done, 1 turn(s), 0s: Say hi transcript: /tmp/x.jsonl")
	if got != "explore-MQM3…-1 (explore) done, 1 turn, <1s: Say hi" {
		t.Fatalf("row = %q", got)
	}
}
