// Package background adds background execution to the bash tool.
package background

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/background/settings"
	"github.com/8-six/truffle/extensions/pig-durable/internal/jobs"
	"github.com/8-six/truffle/extensions/pig-durable/internal/journal"
)

// Register adds the bash tool with background jobs to e. isChild tells a subagent's session, whose bash stays PiG's
// own. gate is closed before a shutdown stops the jobs, so they stay recorded as running.
func Register(e *sdk.Extension, gate *journal.Gate, isChild func(sdk.Context) bool) *Module {
	r := jobs.New(settings.Defaults().KeepFinished)
	m := &Module{jobs: r, gate: gate, isChild: isChild}
	e.RegisterTool(bashTool(m))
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
	e.OnSessionShutdown(func(ctx sdk.Context, _ map[string]any) (any, error) {
		if !isChild(ctx) {
			gate.Close()
		}

		shutdownJobs(r)

		return struct{}{}, nil
	})

	return m
}

// The glyphs this package draws, matching the frontend's style/glyphs.go: an extension cannot import the frontend, so
// it keeps its own copy of the tokens it uses.
const (
	glyphEllipsis = "…" // rows left out
)

// MessageType identifies the completion messages the extension sends to the session.
const MessageType = "pig-background"
