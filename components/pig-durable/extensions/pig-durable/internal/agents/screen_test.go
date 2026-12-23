package agents

import (
	"strings"
	"testing"
)

func TestScreenRows_ListsModesThenRuns(t *testing.T) {
	r := Report{Modes: []ModeInfo{{Name: "plan", Description: "Plan first", Active: true}}}

	if rows := screenRows(nil, r); len(rows) != 2 {
		t.Errorf("without runs = %q", rows)
	}

	r.Runs = []RunInfo{{ID: "a1", Mode: "explore", Status: "running", Description: "look"}}

	text := strings.Join(screenRows(nil, r), "\n")
	if !strings.Contains(text, "plan  Plan first") || !strings.Contains(text, "a1  explore  running  look") {
		t.Errorf("rows = %q", text)
	}
}
