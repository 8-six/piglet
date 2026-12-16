// Package crush is the crush extension of pig-crush: tool card bodies, the live state file the frontend's sidebar
// reads, the todo tool, /sessions and the /context, /tools, /cost and /prompts screens.
package crush

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/cards"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Extension is the factory PiG calls. It registers the screens (/sessions, /context, /tools, /cost, /prompts), the
// overlay commands (/quota, /checkpoints, /agents, /todo, /pruned), the tool card renderer and the listeners that keep
// the live file the frontend reads.
func Extension() *sdk.Extension {
	e := sdk.New("crush")
	live := &state{}

	e.ToolRenderer(cards.Renderer(bodies))

	e.Command("sessions", "List and switch to another session of this workspace", sessionsCommand)
	e.Command("context", "What fills the context window: breakdown, plan usage, session tokens and cost",
		screenCommand(live, "Context", contextRows))
	e.Command("tools", "Every tool by source, with declaration size and calls", screenCommand(live, "Tools", toolRows))
	e.Command("cost", "Session tokens and cost by kind", screenCommand(live, "Cost", costRows))
	e.Command("quota", "The provider's plan usage and quota", overlayCommand(live, "Quota"))
	e.Command("checkpoints", "Files the agent changed, with undo, redo and restore",
		overlayCommand(live, "Checkpoints"))
	e.Command("agents", "Primary modes and subagent runs", overlayCommand(live, "Agents"))
	e.Command("todo", "The to-do list", overlayCommand(live, "To-Do"))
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
