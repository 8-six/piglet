package chat

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/truffle/frontend/style"
)

func TestMixMessages_PromptMarkerAndFooter(t *testing.T) {
	c := Chat{footer: fe.Footer{Provider: "p", Model: "m"}}

	if got := plainText(c.mixUser("hello", 40)); !strings.Contains(got, "› hello") {
		t.Errorf("user = %q", got)
	}

	if got := plainText(c.mixAssistant("hello", 40)); strings.TrimSpace(got) != "hello" {
		t.Errorf("assistant = %q", got)
	}

	if got := plainText(c.turnFooter(&fe.TurnUsage{Output: 5}, 60)); !strings.Contains(got, "p/m") {
		t.Errorf("footer = %q", got)
	}

	if c.turnFooter(nil, 60) != nil {
		t.Error("no usage has a footer")
	}

	if got := plainText([]string{ModelSpec(style.Palette{}, "x", "y/z")}); got != "y/z" {
		t.Errorf("spec = %q", got)
	}
}
