package crushcacheawareprune

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-shared/hosttest"
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

func TestExtensionRegistersItsSurface(t *testing.T) {
	reg := hosttest.Serve(t, Extension()).Reg

	if reg.Name != "crush-cache-aware-prune" {
		t.Errorf("name = %q", reg.Name)
	}

	tools := make([]string, 0, len(reg.Tools))
	commands := make([]string, 0, len(reg.Commands))
	events := make([]string, 0, len(reg.Handlers))

	for _, tool := range reg.Tools {
		tools = append(tools, tool.Name)
	}

	for _, c := range reg.Commands {
		commands = append(commands, c.Name)
	}

	for _, h := range reg.Handlers {
		events = append(events, h.Event)
	}

	slices.Sort(events)

	wantEvents := []string{
		sdk.EventAgentEnd, sdk.EventContext, sdk.EventMessageEnd, sdk.EventModelSelect, sdk.EventSessionCompact,
		sdk.EventSessionStart,
	}
	slices.Sort(wantEvents)

	if !slices.Equal(tools, []string{engine.CompressTool}) {
		t.Errorf("tools = %v", tools)
	}

	if !slices.Equal(commands, []string{"prune"}) {
		t.Errorf("commands = %v", commands)
	}

	if !slices.Equal(events, wantEvents) {
		t.Errorf("events = %v, want %v", events, wantEvents)
	}
}

func TestPruneCommandOverTheWire(t *testing.T) {
	h := hosttest.Serve(t, Extension())

	for _, args := range []string{"off", "on", "now"} {
		if res := h.Command("prune", args); res.Error != nil {
			t.Errorf("/prune %s failed: %s", args, res.Error.Message)
		}
	}

	res := h.Command("prune", "sideways")
	if res.Error == nil || !strings.Contains(res.Error.Message, engine.ErrSubcommand.Error()) {
		t.Errorf("/prune sideways = %+v, want the unknown-subcommand error", res.Error)
	}
}

func TestCompressToolOverTheWire(t *testing.T) {
	h := hosttest.Serve(t, Extension())

	res := h.Tool(engine.CompressTool, map[string]any{"tool_call_ids": []any{"a", "b"}, "summary": "found X"})
	if res.Error != nil {
		t.Fatalf("compress failed: %s", res.Error.Message)
	}

	var text string

	err := json.Unmarshal(res.Result, &text)
	if err != nil || !strings.Contains(text, "Compressed the output of 2 tool call(s)") {
		t.Errorf("result = %s, %v", res.Result, err)
	}

	res = h.Tool(engine.CompressTool, map[string]any{"summary": "no ids"})
	if res.Error == nil {
		t.Error("compress without tool call IDs succeeded")
	}
}

func TestContextEventLeavesAnEmptyRequestAlone(t *testing.T) {
	h := hosttest.Serve(t, Extension())

	res := h.Event(sdk.EventContext, map[string]any{"messages": []any{}})
	if res.Error != nil {
		t.Fatalf("context event failed: %s", res.Error.Message)
	}

	if strings.Contains(string(res.Result), "messages") {
		t.Errorf("result = %s, want no rewritten messages", res.Result)
	}
}
