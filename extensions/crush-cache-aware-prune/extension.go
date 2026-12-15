// Package crushcacheawareprune is the crush-cache-aware-prune extension of pig-crush: it replaces stale tool output
// with short placeholders when that costs no prompt-cache rebuild, caps the context of long-window models, offers the
// optional crush_compress tool, owns the "Pruning" settings page and publishes its figures for the live file. It
// descends from pigpen's pig-cache-aware-engine. This file only wires the SDK surfaces; the logic is in
// internal/engine.
package crushcacheawareprune

import (
	"os"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

// Extension is the factory PiG calls: it builds the extension that prunes stale tool output from each request, caps the
// context, offers the crush_compress tool and the /prune command, and publishes its figures.
//
// The settings come from the agent directory and the working directory at the time of the call, and are read again at
// the start of each session.
func Extension() *sdk.Extension {
	state := engine.NewState()
	cwd, _ := os.Getwd()
	dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
	state.UseSettings(dir, cwd)

	e := sdk.New("crush-cache-aware-prune")
	e.OnEvent(sdk.EventSessionStart, sessionStart(state))
	e.OnEvent(sdk.EventContext, contextEvent(state))
	e.OnEvent(sdk.EventMessageEnd, messageEnd(state))
	e.OnEvent(sdk.EventAgentEnd, agentEnd(state))
	e.OnEvent(sdk.EventSessionCompact, sessionCompact(state))
	e.OnEvent(sdk.EventModelSelect, modelSelect(state))
	e.RegisterCommand("prune", sdk.CommandOptions{
		Description:            pruneDescription,
		Handler:                pruneCommand(state),
		GetArgumentCompletions: pruneCompletions,
	})
	e.RegisterTool(compressTool(state))
	e.ToolRenderer(cardResolver)

	return e
}
