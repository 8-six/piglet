package crushagents

import (
	"strings"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
)

func TestUnknownPrimaryMode(t *testing.T) {
	a := newAgents()
	err := a.switchTo(sdk.Context{}, "no-such-mode")

	if err == nil || !strings.Contains(err.Error(), "no primary mode") {
		t.Fatalf("error = %v", err)
	}

	if got := modeNames([]mode.Mode{{Name: "plan"}, {Name: "build"}}); got != "plan, build" {
		t.Fatalf("names = %q", got)
	}
}
