package agents

import (
	"strings"
	"testing"
)

func TestCommands_SwitchStopBackgroundAndReload(t *testing.T) {
	s := serve(t)

	for _, tt := range []struct{ command, args, notice string }{
		{SwitchCommand, "nope", "no primary mode"},
		{SwitchCommand, "plan", "Mode: "},
		{SwitchCommand, "default", "Mode: default"},
		{SwitchCommand, "", "Mode: "},
		{StopCommand, "", "usage: /agent-stop"},
		{StopCommand, "x", "no subagent"},
		{BackgroundCommand, "", "No subagent is running in the foreground."},
		{ReloadCommand, "", "Reloaded "},
		{CleanCommand, "", "git "},
	} {
		if failure := s.Command(tt.command, tt.args); failure != "" {
			t.Fatalf("/%s %s: %s", tt.command, tt.args, failure)
		}

		if got := s.Notice(); !strings.Contains(got, tt.notice) {
			t.Errorf("/%s %s notified %q, want %q", tt.command, tt.args, got, tt.notice)
		}
	}
}
