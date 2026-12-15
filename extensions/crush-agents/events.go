package crushagents

import (
	"sync"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/cast"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mention"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/primary"
)

// sessionStart reloads settings and modes for the session's directory, selects the primary mode (the --agent flag, else
// the defaultMode setting), announces the settings page and publishes the report. A child session only learns that it
// is one.
func sessionStart(a *agents) sdk.EventFunc {
	var once sync.Once

	announce := announcer()

	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		if a.childOf(ctx) != nil {
			return noResult()
		}

		a.touch(ctx)
		a.load(ctx.Cwd())

		err := a.takeLoadErr()
		if err != nil {
			ctx.Notify("crush-agents: "+err.Error(), "warning")
		}

		a.refreshSkills(ctx)

		if ctx.HasUI() {
			err := a.registerMentionCompletion(ctx)
			if err != nil {
				ctx.Notify("crush-agents: @ completion unavailable: "+err.Error(), "warning")
			}
		}

		a.startMode(ctx)
		announce(ctx)

		once.Do(func() {
			// Events are best effort; without the bus the panel stays empty.
			_, _ = ctx.Events().On(AgentsRequest, func(_ sdk.Context, _ any) error {
				a.forget()
				a.publish()

				return nil
			})
		})

		a.publish()

		return noResult()
	}
}

// startMode selects the mode the --agent flag names, else the defaultMode setting.
func (a *agents) startMode(ctx sdk.Context) {
	name := a.settingsNow().DefaultMode

	flag, err := ctx.GetFlag(AgentFlag)
	if err == nil {
		if s, ok := flag.(string); ok && s != "" {
			name = s
		}
	}

	if name == "" || name == primary.Default {
		return
	}

	err = a.switchTo(ctx, name)
	if err != nil {
		ctx.Notify("crush-agents: "+err.Error(), "warning")
	}
}

// beforeAgentStart adds the active mode's prompt to the main session's system prompt, and a hidden note about any
// subagent or subagent mode the user's prompt mentions with `@`.
func beforeAgentStart(a *agents) sdk.EventFunc {
	return func(ctx sdk.Context, data map[string]any) (any, error) {
		if a.childOf(ctx) != nil {
			return noResult()
		}

		a.touch(ctx)

		result := map[string]any{}

		base, _ := ctx.GetSystemPrompt()
		if prompt := a.primary.SystemPrompt(base); prompt != "" {
			result["systemPrompt"] = prompt
		}

		text := cast.As[string](data["prompt"])

		a.refreshSkills(ctx)

		note := mention.Note(text, a.registry.Snapshots(), a.catalogNow().Subagents(), time.Now())

		if skills := mention.SkillNote(text, a.skillsNow(), a.subagentNames()); skills != "" {
			if note != "" {
				note += "\n\n"
			}

			note += skills
		}

		if note != "" {
			result["message"] = map[string]any{"customType": MentionType, "content": note, "display": false}
		}

		if len(result) == 0 {
			return noResult()
		}

		return result, nil
	}
}

// toolCall enforces the permission rules.
func toolCall(a *agents) sdk.EventFunc { return a.checkToolCall }

// toolExecutionStart remembers the main session's latest context, for work that outlives a handler.
func toolExecutionStart(a *agents) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		a.touch(ctx)

		return noResult()
	}
}

// sessionShutdown disposes of every subagent when the main session ends; a child's shutdown leaves them.
func sessionShutdown(a *agents) sdk.EventFunc {
	return func(ctx sdk.Context, _ map[string]any) (any, error) {
		if a.childOf(ctx) == nil {
			a.registry.DisposeAll()
		}

		return noResult()
	}
}

// noResult is what an event handler returns when it changes nothing.
func noResult() (any, error) {
	return nil, nil //nolint:nilnil // PiG's handler signature
}
