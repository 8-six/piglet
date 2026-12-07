package crushclaudeagent

import (
	"slices"
	"testing"

	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func registered(h *fakeHost) (commands, tools, events []string) {
	for _, c := range h.reg.Commands {
		commands = append(commands, c.Name)
	}

	for _, tool := range h.reg.Tools {
		tools = append(tools, tool.Name)
	}

	for _, e := range h.reg.Handlers {
		events = append(events, e.Event)
	}

	slices.Sort(commands)
	slices.Sort(tools)
	slices.Sort(events)

	return commands, tools, events
}

func TestExtensionRegistersItsSurfaceOutsideAHost(t *testing.T) {
	h := serve(t, Extension())
	commands, tools, events := registered(h)

	// PiG refuses an extension whose name differs from its directory.
	if h.reg.Name != "crush-claude-agent" {
		t.Errorf("name = %q", h.reg.Name)
	}

	if !slices.Equal(commands, []string{FastCommand}) {
		t.Errorf("commands = %v: /account needs an agent directory", commands)
	}

	// crush-web-tools owns web_search and web_fetch.
	if len(tools) != 0 {
		t.Errorf("tools = %v", tools)
	}

	for _, event := range []string{
		sdk.EventSessionStart, sdk.EventBeforeAgentStart, "agent_start", "turn_start",
		"session_before_compact", "session_before_tree", "session_compact", "session_compact_failed", "session_tree",
		"session_shutdown", "tool_call",
	} {
		if !slices.Contains(events, event) {
			t.Errorf("no handler for %s", event)
		}
	}
}

func TestExtensionRegistersTheAccountCommandWithAnAgentDirectory(t *testing.T) {
	commands, _, _ := registered(serveApp(t, appIn(t, t.TempDir())))

	if !slices.Equal(commands, []string{AccountCommand, FastCommand}) {
		t.Errorf("commands = %v", commands)
	}
}

func TestExtensionRegistersNoWebToolsWhenTheyAreOff(t *testing.T) {
	a := newApp()
	off := false
	a.config.Provider.WebTools = &off

	_, tools, _ := registered(serveApp(t, a))
	if len(tools) != 0 {
		t.Errorf("tools = %v, want none with provider.webTools off", tools)
	}
}

func TestExtensionsDoNotShareState(t *testing.T) {
	a, b := Extension(), Extension()
	if a == b {
		t.Fatal("Extension returned the same value twice")
	}
}
