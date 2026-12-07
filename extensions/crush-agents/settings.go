package crushagents

import (
	"sync"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/settings"
)

// announcer announces the page when a session starts and whenever it is asked for (the crush extension may subscribe
// after this one started). Without pig-crush nobody listens.
func announcer() func(sdk.Context) {
	var once sync.Once

	return func(ctx sdk.Context) {
		dir, _ := sdk.AgentDir()
		if dir == "" {
			return
		}

		page := settingsPage(settings.GlobalPath(dir))
		if cwd := ctx.Cwd(); cwd != "" {
			page.Project = settings.ProjectPath(cwd)
		}

		once.Do(func() {
			_, _ = ctx.Events().On(SettingsRequest, func(ctx sdk.Context, _ any) error {
				return ctx.Events().Emit(SettingsChannel, page)
			})
		})

		_ = ctx.Events().Emit(SettingsChannel, page)
	}
}

const (
	typeBool, typeInt, typeString = "bool", "int", "string"
	pageTitle                     = "Agents"
	settingsStep                  = 5
	maxConcurrentLimit            = 32
	maxDepthLimit                 = 8
	maxTurnsLimit                 = 500
	maxGraceTurnsLimit            = 20
	maxFinishedLimit              = 200
	tabOrder                      = 60 // after pig-crush's own tabs, the Pruning page and the Checkpoints page
)

// settingsPage is the page for the global file at file; a workspace .pi/crush-agents.json still wins for the keys it
// sets. Every key of the configuration is a field except the permission rules, which are lists of patterns that stay in
// the file.
func settingsPage(file string) Tab {
	d := settings.Defaults()

	return Tab{
		ID: "crush-agents", Title: pageTitle, Order: tabOrder, File: file,
		Note: "Saved to " + file + ". Applies from the next session or /agent-reload. Permission rules stay in the " +
			"file; a workspace .pi/crush-agents.json wins for the keys it sets, marked project.",
		Groups: []TabGroup{
			{Title: "Modes", Fields: []TabField{
				{
					Key: "defaultMode", Label: "Start in mode", Type: typeString, Default: d.DefaultMode,
					Help: "The primary mode a session starts in; empty leaves the session as it is.",
				},
				{
					Key: "cycleKey", Label: "Cycle key", Type: typeString, Default: d.CycleKey,
					Help: "The shortcut that switches to the next primary mode; empty turns it off.",
				},
			}},
			{Title: "Subagents", Fields: []TabField{
				{
					Key: "subagents.maxConcurrent", Label: "Running at once", Type: typeInt, Min: 1, Max: maxConcurrentLimit,
					Default: d.Subagents.MaxConcurrent, Help: "Runs that go at once; more wait in a queue.",
				},
				{
					Key: "subagents.maxDepth", Label: "Nesting depth", Type: typeInt, Max: maxDepthLimit,
					Default: d.Subagents.MaxDepth,
					Help:    "Levels of subagents that may start their own; 0 means none.",
				},
				{
					Key: "subagents.defaultMaxTurns", Label: "Turn limit", Type: typeInt, Max: maxTurnsLimit, Step: settingsStep,
					Default: d.Subagents.DefaultMaxTurns, Help: "Turns a run may take when its mode sets no limit; 0 is unlimited.",
				},
				{
					Key: "subagents.graceTurns", Label: "Grace turns", Type: typeInt, Max: maxGraceTurnsLimit,
					Default: d.Subagents.GraceTurns,
					Help:    "Turns past the limit a run may take to wrap up before it is stopped.",
				},
				{
					Key: "subagents.background", Label: "Run in background", Type: typeBool, Default: d.BackgroundByDefault(),
					Help: "Start runs asynchronously unless the call says otherwise.",
				},
				{
					Key: "subagents.keepFinished", Label: "Finished runs kept", Type: typeInt, Max: maxFinishedLimit,
					Step:    settingsStep,
					Default: d.Subagents.KeepFinished, Help: "Finished runs that stay listed and resumable.",
				},
			}},
			{Title: "Worktrees", Fields: []TabField{
				{
					Key: "worktrees.enabled", Label: "Offer worktrees", Type: typeBool, Default: d.WorktreesEnabled(),
					Help: "Give the agent tool a worktree parameter (needs /reload).",
				},
				{
					Key: "worktrees.default", Label: "Worktree by default", Type: typeBool, Default: d.Worktrees.Default,
					Help: "Start a run in its own git worktree when neither the call nor the mode says.",
				},
			}},
		},
	}
}
