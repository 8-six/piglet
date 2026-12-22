package agents

import (
	"github.com/8-six/truffle/extensions/pig-kit/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-durable/internal/permission"
	"github.com/8-six/truffle/extensions/pig-durable/internal/settings"
)

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field

// announcer announces the permissions and agents pages when a session starts and whenever they are asked for (the
// truffle-core extension may subscribe after this one started). Without truffle nobody listens.
func announcer() func(sdk.Context) {
	var permissionPages, agentPages settingspage.Announcer

	return func(ctx sdk.Context) {
		dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
		if dir == "" {
			return
		}

		permissionPages.Announce(ctx, permissionSettingsPage(permission.Path(dir)))

		page := settingsPage(settings.GlobalPath(dir))
		if cwd := ctx.Cwd(); cwd != "" {
			page.Project = settings.ProjectPath(cwd)
		}

		agentPages.Announce(ctx, page)
	}
}

const (
	typeBool, typeInt, typeString = "bool", "int", "string"
	pageTitle                     = "Agents"
	permissionsTitle              = "Permissions"
	settingsStep                  = 5
	maxConcurrentLimit            = 32
	maxDepthLimit                 = 8
	maxTurnsLimit                 = 500
	maxGraceTurnsLimit            = 20
	maxFinishedLimit              = 200
	permissionTabOrder            = 45 // after the Pruning page
	tabOrder                      = 60 // after truffle's own tabs and the Pruning page
)

// permissionSettingsPage is the Permissions page for permissions.json at file.
func permissionSettingsPage(file string) Tab {
	field := func(key, label, kind string, def any, help string) TabField {
		return TabField{Key: key, Label: label, Type: kind, Default: def, Help: help}
	}

	return Tab{
		ID: "pig-agents-permissions", Title: permissionsTitle, Order: permissionTabOrder, File: file,
		Note: "Saved to " + file + ". Rules go in its \"permission\" map, in pigpen's format: a tool, or a tool " +
			"with wildcard patterns over its command or path, set to allow, ask or deny; the last matching rule wins. " +
			"A convenience, not a sandbox: docs/ref/permissions.md lists what a rule cannot catch.",
		Groups: []TabGroup{{Title: permissionsTitle, Fields: []TabField{
			field("enabled", "Permission rules", typeBool, false, "Check each tool call against the rules."),
			field("yoloMode", "Yolo mode", typeBool, false, "Allow what the rules would ask about."),
			field("permission.*", "Default", typeString, "", "allow, ask or deny for a call no rule names; empty allows."),
		}}},
	}
}

// settingsPage is the page for the global file at file; a workspace .pi/pig-agents.json still wins for the keys it
// sets.
// modesGroup is the settings page's group of the start mode and the two keys.
func modesGroup(d settings.Settings) TabGroup {
	return TabGroup{Title: "Modes and keys", Fields: []TabField{
		{
			Key: "defaultMode", Label: "Start in mode", Type: typeString, Default: d.DefaultMode,
			Help: "The primary mode a session starts in; empty leaves the session as it is.",
		},
		{
			Key: "cycleKey", Label: "Cycle key", Type: typeString, Default: d.CycleKey,
			Help: "The shortcut that switches to the next primary mode; empty turns it off.",
		},
		{
			Key: "backgroundKey", Label: "Background key", Type: typeString, Default: d.BackgroundKey,
			Help: "A shortcut that moves the subagent you wait on to the background, as /agent-bg does; empty by default. " +
				"Truffle uses ctrl+b without it.",
		},
	}}
}

func settingsPage(file string) Tab {
	d := settings.Defaults()

	return Tab{
		ID: "pig-agents", Title: pageTitle, Order: tabOrder, File: file,
		Note: "Saved to " + file + ". Applies from the next session or /agent-reload. A workspace " +
			".pi/pig-agents.json wins for the keys it sets, marked project.",
		Groups: []TabGroup{
			modesGroup(d),
			{Title: "Subagents", Fields: []TabField{
				{
					Key: "subagents.maxConcurrent", Label: "Running at once", Type: typeInt, Min: 1, Max: maxConcurrentLimit,
					Unit: "jobs", Default: d.Subagents.MaxConcurrent, Help: "Runs that go at once; more wait in a queue.",
				},
				{
					Key: "subagents.maxDepth", Label: "Nesting depth", Type: typeInt, Max: maxDepthLimit, Unit: "levels",
					Default: d.Subagents.MaxDepth, Help: "Levels of subagents that may start their own; 0 means none.",
				},
				{
					Key: "subagents.defaultMaxTurns", Label: "Turn limit", Type: typeInt, Max: maxTurnsLimit, Step: settingsStep,
					Unit: "turns", Default: d.Subagents.DefaultMaxTurns,
					Help: "Turns a run may take when its mode sets no limit; 0 is unlimited.",
				},
				{
					Key: "subagents.graceTurns", Label: "Grace turns", Type: typeInt, Max: maxGraceTurnsLimit, Unit: "turns",
					Default: d.Subagents.GraceTurns,
					Help:    "Turns past the limit a run may take to wrap up before it is stopped.",
				},
				{
					Key: "subagents.background", Label: "Run in background", Type: typeBool, Default: d.BackgroundByDefault(),
					Help: "Start runs asynchronously unless the call says otherwise.",
				},
				{
					Key: "subagents.keepFinished", Label: "Finished runs kept", Type: typeInt, Max: maxFinishedLimit, Unit: "runs",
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
