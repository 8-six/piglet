// Package background adds background execution to the bash tool.
package background

import (
	"sync"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/8-six/piglin/extensions/pig-kit/subcommand"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/piglin/extensions/pig-durable/internal/background/settings"
	"github.com/8-six/piglin/extensions/pig-durable/internal/jobs"
	"github.com/8-six/piglin/extensions/pig-durable/internal/journal"
)

// Register adds bash with background jobs. Subagents keep PiG's bash. Close gate before shutdown, so jobs stay recorded
// as running.
func Register(e *sdk.Extension, gate *journal.Gate, isChild func(sdk.Context) bool) *Module {
	r := jobs.New(settings.Defaults().KeepFinished)
	m := &Module{jobs: r, gate: gate, isChild: isChild}
	e.RegisterTool(bashTool(m))
	e.ToolRenderer(cardResolver(r))
	e.MessageRenderer(MessageType, messageRenderer)
	e.RegisterCommand("bg", sdk.CommandOptions{
		Description: "Move the running command to the background, or list the jobs", Handler: bgCommand(r),
		GetArgumentCompletions: subcommand.Completions(bgSubcommands(r)),
	})
	e.Shortcut("ctrl+shift+b", "Move bash to the background", promoteShortcut(r))

	announce := announcer()

	var once sync.Once

	e.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		announce(ctx)
		once.Do(func() {
			// best effort: only the frontend asks
			_, _ = ctx.Events().On(JobsRequest, func(ctx sdk.Context, _ any) error {
				publishJobs(ctx, r)

				return nil
			})
		})
		cleanupLogs()

		return struct{}{}, nil
	})
	e.OnSessionShutdown(func(ctx sdk.Context, _ map[string]any) (any, error) {
		if !isChild(ctx) {
			gate.Close()
		}

		if n := shutdownJobs(r); n > 0 && ctx.HasUI() {
			ctx.Notify("Stopped "+rowtext.Plural(n, "background job")+" of the session that ended.", "warning")
		}

		return struct{}{}, nil
	})

	return m
}

// MessageType identifies the completion messages the extension sends to the session.
const MessageType = "pig-background"
