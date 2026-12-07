package crushagents

import (
	"slices"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

func TestExtensionRegistersItsSurface(t *testing.T) {
	reg := hosttest.Serve(t, Extension()).Reg

	if reg.Name != "crush-agents" {
		t.Errorf("name = %q", reg.Name)
	}

	tools := make([]string, 0, len(reg.Tools))
	for _, tool := range reg.Tools {
		tools = append(tools, tool.Name)
	}

	commands := make([]string, 0, len(reg.Commands))
	for _, c := range reg.Commands {
		commands = append(commands, c.Name)
	}

	flags := make([]string, 0, len(reg.Flags))
	for _, f := range reg.Flags {
		flags = append(flags, f.Name)
	}

	events := make([]string, 0, len(reg.Handlers))
	for _, h := range reg.Handlers {
		events = append(events, h.Event)
	}

	slices.Sort(events)

	wantEvents := []string{
		sdk.EventBeforeAgentStart, sdk.EventSessionShutdown, sdk.EventSessionStart, sdk.EventToolCall,
		sdk.EventToolExecutionStart,
	}
	slices.Sort(wantEvents)

	if !slices.Equal(tools, []string{"agent"}) {
		t.Errorf("tools = %v", tools)
	}

	if want := []string{SwitchCommand, StopCommand, CleanCommand, ReloadCommand}; !slices.Equal(commands, want) {
		t.Errorf("commands = %v, want %v", commands, want)
	}

	if !slices.Equal(flags, []string{AgentFlag}) {
		t.Errorf("flags = %v", flags)
	}

	if !slices.Equal(events, wantEvents) {
		t.Errorf("events = %v, want %v", events, wantEvents)
	}
}

func TestRegisteredAgentToolOffersEveryAction(t *testing.T) {
	reg := hosttest.Serve(t, Extension()).Reg

	properties := reg.Tools[0].Properties(t)
	for _, name := range []string{"action", "prompt", "id", "message", "wait"} {
		if properties[name] == nil {
			t.Errorf("agent tool has no %q parameter", name)
		}
	}
}
