package pigclaudeagent

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestRegister_DeclaresTheProviderCommandAndHandlers(t *testing.T) {
	a := testApp(t)
	p := startPiG(t, t.TempDir(), func(e *sdk.Extension) { register(e, a) })
	reg, _ := p.register["register"].(map[string]any)

	names := func(key, field string) []string {
		list, _ := reg[key].([]any)
		out := make([]string, 0, len(list))

		for _, raw := range list {
			item, _ := raw.(map[string]any)
			name, _ := item[field].(string)
			out = append(out, name)
		}

		return out
	}

	if !slices.Contains(names("providers", "name"), ProviderID) || !slices.Contains(names("commands", "name"), "claude") {
		t.Errorf("register = %v", reg)
	}

	events := names("handlers", "event")
	for _, want := range []string{"session_start", "session_compact", "session_shutdown", "tool_call", "turn_start"} {
		if !slices.Contains(events, want) {
			t.Errorf("no handler for %s in %v", want, events)
		}
	}

	p.results["getSessionId"] = "pi-1"
	p.results["getBranch"] = []any{}

	for _, event := range events {
		p.emit(event, frame{})
	}
}

func TestExtension_HasTheName(t *testing.T) {
	t.Setenv("PIG_CODING_AGENT_DIR", t.TempDir())
	t.Setenv("PATH", t.TempDir())

	if Extension() == nil || Name != "pig-claude-agent" {
		t.Error("no extension")
	}
}
