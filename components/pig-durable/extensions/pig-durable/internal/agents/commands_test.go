package agents

import (
	"strings"
	"testing"
)

func TestAgentCommand_RunsItsSubcommands(t *testing.T) {
	s := serve(t)

	for args, notice := range map[string]string{
		"mode nope": "no primary mode", "mode plan": "Mode: plan", "mode default": "Mode: default", "mode": "Mode: ",
		"stop": "usage: /agent stop", "stop x": "no subagent", "bg": "No subagent is running in the foreground.",
		"reload": "Reloaded ", "clean": "git ", "clean --force": "--force needs the ID", "plan": "usage: /agent [mode",
	} {
		if failure := s.Command(Command, args); failure != "" {
			t.Fatalf("/agent %s: %s", args, failure)
		}

		if got := s.Notice(); !strings.Contains(got, notice) {
			t.Errorf("/agent %s notified %q, want %q", args, got, notice)
		}
	}
}
