package chat

import (
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func TestPassing_KeepsAnswersInTheChat(t *testing.T) {
	for text, want := range map[string]bool{
		"Mode: plan": true, "No background jobs.": true, "Goal paused": false, "Added work. Log in once": false,
	} {
		if got := Passing(fe.Toast{Text: text, Source: "pig-durable"}); got != want {
			t.Errorf("%q = %v", text, got)
		}
	}

	if Passing(fe.Toast{Text: "Mode: plan", Source: HostSource}) {
		t.Error("a notice of PiG passes")
	}
}
