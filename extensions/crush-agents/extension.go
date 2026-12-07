// Package crushagents provides primary modes, subagents and permission rules for PiG sessions.
package crushagents

import (
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// Extension is the factory PiG calls. PiG gives every session its own instance, child sessions included.
func Extension() *sdk.Extension {
	a := newAgents()

	e := sdk.New("crush-agents")
	e.Flag(AgentFlag, sdk.FlagOptions{Description: "Primary mode to start in (crush-agents)", Type: sdk.FlagString})
	e.RegisterTool(agentTool(a))
	e.ToolRenderer(cardResolver)
	e.RegisterCommand(SwitchCommand, sdk.CommandOptions{
		Description: switchDescription, Handler: switchCommand(a),
		GetArgumentCompletions: commandCompletion(a, SwitchCommand),
	})
	e.RegisterCommand(StopCommand, sdk.CommandOptions{
		Description: stopDescription, Handler: stopCommand(a),
		GetArgumentCompletions: commandCompletion(a, StopCommand),
	})
	e.RegisterCommand(CleanCommand, sdk.CommandOptions{
		Description: cleanDescription, Handler: cleanCommand(a),
		GetArgumentCompletions: commandCompletion(a, CleanCommand),
	})
	e.RegisterCommand(ReloadCommand, sdk.CommandOptions{
		Description: reloadDescription, Handler: reloadCommand(a),
		GetArgumentCompletions: commandCompletion(a, ReloadCommand),
	})

	if key := a.settingsNow().CycleKey; key != "" {
		e.Shortcut(key, cycleDescription, cycleShortcut(a))
	}

	e.OnEvent(sdk.EventSessionStart, sessionStart(a))
	e.OnEvent(sdk.EventBeforeAgentStart, beforeAgentStart(a))
	e.OnEvent(sdk.EventToolCall, toolCall(a))
	e.OnEvent(sdk.EventToolExecutionStart, toolExecutionStart(a))
	e.OnSessionShutdown(sessionShutdown(a))

	return e
}
