package piglincore

import (
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestUnknownCommand_SparesPathsAndKnownNames(t *testing.T) {
	t.Parallel()

	known := []sdk.CommandInfo{{Name: "todo"}, {Name: "skill:go"}}

	for text, want := range map[string]string{
		"/help": "help", "/theme dark": "theme", "/todo": "", "/skill:go now": "",
		"/tmp": "", "/home/me/x.go fails": "", "/ is the root": "", "hello /help": "", "//": "",
	} {
		if got := unknownCommand(text, known); got != want {
			t.Errorf("%q = %q, want %q", text, got, want)
		}
	}
}
