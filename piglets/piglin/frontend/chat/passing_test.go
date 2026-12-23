package chat

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestPassing_KeepsAnswersInTheChat(t *testing.T) {
	for text, want := range map[string]bool{
		"Mode: plan": true, "Model: mock-2": true, "No background jobs.": true, "Session name set: a": true,
		"Session compacted 2 times": false, "Goal paused": false, "Added work. Log in once": false,
	} {
		if got := Passing(fe.Toast{Text: text}); got != want {
			t.Errorf("%q = %v", text, got)
		}
	}

	if Passing(fe.Toast{Text: "Restored nothing", Level: fe.ToastError}) {
		t.Error("an error passes")
	}
}
