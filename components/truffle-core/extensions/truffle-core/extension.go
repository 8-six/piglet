// Package trufflecore is the core extension of Truffle: tool card bodies, the live state file the frontend
// reads, the todo tool, /sessions and the /context, /tools, /cost and /prompts screens.
package trufflecore

import (
	"fmt"

	"github.com/8-six/truffle/extensions/pig-kit/cards"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// sessionStart starts the live state and puts the skills in the `@` list.
func sessionStart(live *state) func(sdk.Context, map[string]any) (any, error) {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		err := addSkillCompletion(ctx)
		if err != nil {
			ctx.Notify(fmt.Sprintf("truffle: skill completion: %v", err), "warning")
		}

		live.listen(ctx)
		live.watchGit(ctx.Cwd())
		live.write(ctx)

		return noResult()
	}
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("truffle-core")
	live := &state{}

	e.ToolRenderer(cards.Renderer(bodies))

	e.Command("sessions", "List and switch to another session of this workspace", sessionsCommand)
	e.Command("context", "What fills the context window: breakdown, plan usage, session tokens and cost",
		screenCommand(live, "Context", contextRows))
	e.Command("tools", "Every tool by source, with declaration size and calls", screenCommand(live, "Tools", toolRows))
	e.Command("cost", "Session tokens and cost by kind", screenCommand(live, "Cost", costRows))
	e.Command("quota", "The provider's plan usage and quota", overlayCommand(live, "Quota"))
	e.Command("agents", "Primary modes and subagent runs", overlayCommand(live, "Agents"))
	e.Command("todo", "The to-do list", overlayCommand(live, todoTitle))
	e.Command("pruned", "Pruned tool output available to restore", overlayCommand(live, "Pruned Results"))

	for key, shortcut := range overlayShortcuts {
		e.ShortcutWithOptions(key, sdk.ShortcutOptions{Description: shortcut.description, Global: true},
			func(ctx sdk.Context) error { return shortcut.run(ctx, "") })
	}

	e.Command("prompts", "The system prompt", promptsCommand(live))
	e.OnSessionStart(sessionStart(live))

	onLiveEvents(e, live)

	// Last, so its session start publishes the list after the start handler above subscribed to it.

	return e
}

// onLiveEvents registers the listeners that keep the live file in step with the session.
func onLiveEvents(e *sdk.Extension, live *state) {
	e.OnEvent(sdk.EventMessageStart, func(_ sdk.Context, data map[string]any) (any, error) {
		live.messageStarted(data)

		return noResult()
	})

	e.OnEvent(sdk.EventMessageUpdate, func(_ sdk.Context, data map[string]any) (any, error) {
		live.messageUpdated(data, settingsPath())

		return noResult()
	})

	for _, event := range []string{
		sdk.EventModelSelect, sdk.EventThinkingLevelSelect, sdk.EventTurnEnd, sdk.EventMessageEnd, sdk.EventAgentEnd,
		sdk.EventToolResult, sdk.EventSessionCompact,
	} {
		e.OnEvent(event, func(ctx sdk.Context, data map[string]any) (any, error) {
			if event == sdk.EventMessageEnd {
				live.messageEnded(data)
			}

			if event == sdk.EventTurnEnd || event == sdk.EventToolResult {
				live.refreshGit()
			}

			if event != sdk.EventToolResult {
				live.write(ctx)
			}

			return noResult()
		})
	}

	e.OnSessionShutdown(func(sdk.Context, map[string]any) (any, error) {
		live.remove()

		return noResult()
	})
}

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}
