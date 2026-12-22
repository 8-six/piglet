package goal

import (
	"strings"
	"testing"
)

func TestSummary_States(t *testing.T) {
	if summary(State{}) != "No goal set." || summary(State{Status: statusCleared}) != "Goal cleared." {
		t.Error("empty states are wrong")
	}

	got := summary(State{Status: "x", Text: "t", Turns: 1, MaxTurns: 2, StopReason: "r", Reason: "why"})
	if !strings.Contains(got, "Turns: 1/2") || !strings.HasSuffix(got, "Stop reason: r (why)") {
		t.Errorf("summary = %q", got)
	}

	if prompt := goalPrompt(State{Text: "ship"}); !strings.Contains(prompt, "Goal: ship") {
		t.Errorf("prompt = %q", prompt)
	}
}
