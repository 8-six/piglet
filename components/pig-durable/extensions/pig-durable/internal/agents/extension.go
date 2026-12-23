// Package agents provides primary modes, subagents and permission rules for PiG sessions.
package agents

import (
	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/journal"
	"github.com/8-six/piglin/extensions/pig-durable/internal/subagent"
)

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}

// Register adds modes, agent tools and the permission gate. Close gate before shutdown, so runs stay recorded as
// running.
func Register(e *sdk.Extension, gate *journal.Gate) *Module {
	a := newAgents()
	a.gate = gate
	a.manager.Record = a.record

	e.Flag(AgentFlag, sdk.FlagOptions{Description: "Primary mode to start in (pig-agents)", Type: sdk.FlagString})
	e.RegisterTool(agentTool(a))
	e.ToolRenderer(cardResolver)
	e.MessageRenderer(subagent.MessageType, reportRenderer)
	e.RegisterCommand(Command, sdk.CommandOptions{
		Description: commandDescription, Handler: agentCommand(a),
		GetArgumentCompletions: subcommand.Completions(a.subcommands()),
	})

	if key := a.settingsNow().CycleKey; key != "" {
		e.Shortcut(key, cycleDescription, cycleShortcut(a))
	}

	if key := a.settingsNow().BackgroundKey; key != "" {
		e.Shortcut(key, backgroundDescription, backgroundShortcut(a))
	}

	e.OnEvent(sdk.EventSessionStart, sessionStart(a))
	e.OnEvent(sdk.EventBeforeAgentStart, beforeAgentStart(a))
	e.OnEvent(sdk.EventToolCall, toolCall(a))
	e.OnEvent(sdk.EventToolExecutionStart, toolExecutionStart(a))
	e.OnSessionShutdown(sessionShutdown(a))

	return &Module{agents: a}
}
