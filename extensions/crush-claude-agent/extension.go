// Package crushclaudeagent is the crush-claude-agent extension of pig-crush: the bridge to Claude Code. It registers
// the claude-bridge provider, which runs Claude models through the local Claude Code CLI under the user's own Claude
// Code login, with Claude Code's web tools behind crush-web-tools' web_search and web_fetch, the fast mode command and
// account profiles. It descends from pigpen's pig-claude-bridge and keeps its behaviour; the one difference is that the
// plan's usage is published as the shared quota event (see quota.go). This file only wires the SDK surfaces.
package crushclaudeagent

import (
	"github.com/MichaelKinsy/PiG/extensions/sdk"
)

// Name is the extension's name, which PiG requires to equal its directory.
const Name = "crush-claude-agent"

// Extension is the factory PiG calls: it loads the configuration, detects the plan and registers the provider, the
// commands and the event handlers.
func Extension() *sdk.Extension {
	e := sdk.New(Name)
	register(e, newApp())

	return e
}

func register(e *sdk.Extension, a *app) {
	e.RegisterProvider(ProviderID, a.provider())

	e.Command(FastCommand, fastDescription, fastCommand(a))

	b := a.bridge

	e.OnSessionStart(sessionStart(a))
	e.OnEvent(sdk.EventBeforeAgentStart, beforeAgentStart(a))
	e.OnEvent("agent_start", call(b.OnAgentStart))
	e.OnEvent("turn_start", call(b.OnTurnStart))
	e.OnEvent("session_before_compact", call(b.OnSessionBeforeCompact))
	e.OnEvent("session_before_tree", call(b.OnSessionBeforeTree))
	e.OnEvent("session_compact", sessionCompact(a))
	e.OnEvent("session_compact_failed", call(b.OnSessionCompactFailed))
	e.OnEvent("session_tree", call(b.OnSessionTree))
	e.OnEvent("session_shutdown", call(b.OnSessionShutdown))
	e.OnEvent("tool_call", toolCall())

	// crush-web-tools owns web_search and web_fetch; the calls Claude Code ran itself are answered over the bus.
	e.OnEvent(sdk.EventSessionStart, webAnswerer(b))

	if a.agentDir != "" {
		e.OnEvent(sdk.EventSessionStart, account(a))
		e.Command(AccountCommand, accountDescription, accountCommand(a))
	}

	e.OnEvent(sdk.EventSessionStart, settingsAnnouncer())
	e.OnEvent(sdk.EventSessionStart, stateAnnouncer(a)) // after account, which picks the plan and the account
}
