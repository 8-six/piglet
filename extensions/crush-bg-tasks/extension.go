// Package crushbash adds background execution to the bash tool.
package crushbash

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/jobs"
	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/settings"
)

// Extension creates the tools and settings page for one session.
func Extension() *sdk.Extension {
	r := jobs.New(settings.Defaults().KeepFinished)
	e := sdk.New("crush-bg-tasks")
	e.RegisterTool(bashTool(r))
	e.ToolRenderer(cardResolver(r))
	e.MessageRenderer(MessageType, messageRenderer)
	e.RegisterCommand("bg", sdk.CommandOptions{
		Description: "Promote a command or stop a background job", Handler: bgCommand(r),
		GetArgumentCompletions: bgCompletions(r),
	})
	e.Shortcut("ctrl+shift+b", "Move bash to the background", promoteShortcut(r))

	announce := announcer()

	e.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		announce(ctx)
		cleanupLogs()

		return struct{}{}, nil
	})
	e.OnSessionShutdown(func(_ sdk.Context, _ map[string]any) (any, error) {
		shutdownJobs(r)

		return struct{}{}, nil
	})

	return e
}
