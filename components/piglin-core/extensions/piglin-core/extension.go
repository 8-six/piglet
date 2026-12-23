// Package piglincore is piglin's core extension: tool card bodies, the live file, /sessions and the commands that
// open the frontend's screens.
package piglincore

import (
	"fmt"

	"github.com/8-six/piglin/extensions/pig-kit/cards"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// sessionStart starts the live state and puts the skills in the `@` list.
func sessionStart(live *state) func(sdk.Context, map[string]any) (any, error) {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		err := addSkillCompletion(ctx)
		if err != nil {
			ctx.Notify(fmt.Sprintf("piglin: skill completion: %v", err), "warning")
		}

		live.open()
		live.listen(ctx)
		live.watchGit(ctx.Cwd())
		live.write(ctx)

		return noResult()
	}
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("piglin-core")
	live := &state{}

	e.ToolRenderer(cards.Renderer(bodies))

	e.Command("sessions", "List and switch to another session of this workspace", sessionsCommand)
	e.Command("context", "What fills the context window: breakdown, plan usage, session tokens and cost",
		overlayCommand(live, "Context"))
	e.Command("tools", "Every tool by source, with declaration size and calls", overlayCommand(live, "Tools"))
	e.Command("cost", "Session tokens and cost by kind", overlayCommand(live, "Cost"))
	e.Command("agents", "Agent modes: what they do, and which one is active", overlayCommand(live, "Agents"))
	e.Command("todo", "The to-do list", overlayCommand(live, todoTitle))
	e.Command("pruned", "Pruned tool output available to restore", overlayCommand(live, "Pruned Results"))

	for key, shortcut := range overlayShortcuts {
		e.ShortcutWithOptions(key, sdk.ShortcutOptions{Description: shortcut.description, Global: true},
			func(ctx sdk.Context) error { return shortcut.run(ctx, "") })
	}

	e.Command("prompts", "The system prompt", overlayCommand(live, "Prompts"))
	e.OnSessionStart(sessionStart(live))
	e.OnEvent(sdk.EventInput, checkInput)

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
				live.writeSoon(ctx)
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
