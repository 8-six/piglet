// Package pigclaudeagent is the pig-claude-agent extension of piglin: the bridge to Claude Code.
package pigclaudeagent

import (
	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Name is the extension's name, which PiG requires to equal its directory.
const Name = "pig-claude-agent"

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New(Name)
	register(e, newApp())

	return e
}

func register(e *sdk.Extension, a *app) {
	if a.usable { // else PiG would pick a model that cannot answer
		e.RegisterProvider(ProviderID, a.provider(a.config.Provider))
	}

	e.RegisterCommand(ClaudeCommand, sdk.CommandOptions{
		Description: claudeDescription, Handler: claudeCommand(a),
		GetArgumentCompletions: subcommand.Completions(subcommands(a)),
	})

	b := a.bridge

	e.OnSessionStart(sessionStart(a))

	if a.login != nil {
		e.OnSessionStart(offerLater(a))
	}

	e.OnEvent(sdk.EventBeforeAgentStart, beforeAgentStart(a))
	e.OnEvent("agent_start", call(b.OnAgentStart))
	e.OnEvent("turn_start", call(b.OnTurnStart))
	e.OnEvent("session_before_compact", call(b.OnSessionBeforeCompact))
	e.OnEvent("session_before_tree", call(b.OnSessionBeforeTree))
	e.OnEvent("session_compact", sessionCompact(a))
	e.OnEvent("session_compact_failed", call(b.OnSessionCompactFailed))
	e.OnEvent("session_tree", call(b.OnSessionTree))
	e.OnEvent("session_shutdown", call(b.OnSessionShutdown))
	e.OnEvent("session_shutdown", endProbes())
	e.OnEvent("tool_call", toolCall())

	if a.agentDir != "" {
		e.OnEvent(sdk.EventSessionStart, account(a))
	}

	e.OnEvent(sdk.EventSessionStart, settingsAnnouncer())
}
