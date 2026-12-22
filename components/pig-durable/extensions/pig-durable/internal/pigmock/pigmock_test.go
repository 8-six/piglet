package pigmock

import (
	"slices"
	"testing"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

func TestHost_RunsCommandsEventsAndTools(t *testing.T) {
	h := Start(t, "/work", func(e *sdk.Extension) {
		e.Command("hi", "says hi", func(ctx sdk.Context, args string) error {
			ctx.Notify("hi "+args+" from "+ctx.Cwd(), "info")

			return nil
		})
		e.RegisterTool(sdk.ToolDefinition{
			Name: "echo", Parameters: sdk.Schema{"type": "object"},
			Execute: func(_ sdk.Context, p map[string]any) (any, error) { return p["v"], nil },
		})
		e.OnEvent("turn_start", func(ctx sdk.Context, _ map[string]any) (any, error) {
			model := ctx.ModelQualified()

			return map[string]any{"model": model}, nil
		})
	})

	if failure := h.Command("hi", "you"); failure != "" || h.Notice() != "hi you from /work" {
		t.Errorf("command = %q, %q", failure, h.Notice())
	}

	result, failure := h.Tool("echo", map[string]any{"v": "x"})
	if failure != "" || result == nil {
		t.Errorf("tool = %v, %q", result, failure)
	}

	if h.Emit("turn_start", map[string]any{}) == nil {
		t.Error("the event returned nothing")
	}

	if !slices.Contains(h.Registered("tools", "name"), "echo") || !slices.Contains(h.Methods(), "ui.notify") {
		t.Errorf("tools = %v, methods = %v", h.Registered("tools", "name"), h.Methods())
	}

	if h.Command("nope", "") == "" {
		t.Error("an unknown command succeeded")
	}
}

func TestAgentDir_IsWhatTheSDKReports(t *testing.T) {
	dir := AgentDir(t)

	got, err := sdk.AgentDir()
	if err != nil || got != dir {
		t.Errorf("agent dir = %q, %v; want %q", got, err, dir)
	}
}
