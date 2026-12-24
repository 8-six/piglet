// Package pigopenrouter shows what OpenRouter offers for a model, keeps the rules for the providers it may use, and
// warns when they leave none. It runs in plain PiG.
package pigopenrouter

import (
	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// providerID is the ID PiG gives OpenRouter.
const providerID = "openrouter"

// Extension is the factory PiG calls. Nothing is read from the network before an OpenRouter model is used or
// /openrouter opens.
func Extension() *sdk.Extension {
	e := sdk.New("pig-openrouter")
	a := newApp(e)

	e.OnSessionStart(a.started)
	e.OnSessionShutdown(a.stopped)
	e.OnEvent(sdk.EventModelSelect, a.used)
	e.OnEvent(sdk.EventAgentStart, a.used)
	e.OnEvent(sdk.EventSessionBeforeCompact, a.reread)
	e.OnEvent(sdk.EventSessionBeforeTree, a.reread)
	e.OnEvent(sdk.EventMessageEnd, a.replied)
	e.OnEvent(sdk.EventAgentEnd, a.ended)

	e.RegisterCommand("openrouter", sdk.CommandOptions{
		Description:            "OpenRouter's providers, routing rules and balance",
		Handler:                a.command,
		GetArgumentCompletions: subcommand.Completions(a.subcommands()),
	})

	return e
}
