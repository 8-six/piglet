package crushcheckpoints

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

const (
	typeBool, typeList = "bool", "list"
	pageTitle          = "Checkpoints"
	tabOrder           = 50 // after pig-crush's own tabs and the Pruning page
)

// announcer announces the page when a session starts and whenever it is asked for (the crush extension may subscribe
// after this one started). Without pig-crush nobody listens.
func announcer() func(sdk.Context) {
	var pages settingspage.Announcer

	return func(ctx sdk.Context) {
		dir, _ := sdk.AgentDir() // without an agent directory the settings keep their defaults
		if dir == "" {
			return
		}

		page := settingsPage(globalPath(dir))

		pages.Announce(ctx, page)
	}
}

// settingsPage is the page for the global file at file; a workspace file still wins for enabled.
func settingsPage(file string) Tab {
	d := defaultConfig()

	return Tab{
		ID: "crush-checkpoints", Title: pageTitle, Order: tabOrder, File: file,
		Note: "Saved to " + file + ". Applies from the next prompt. A workspace .pi/crush-checkpoints.json may turn " +
			"checkpoints on or off.",
		Groups: []TabGroup{{Title: pageTitle, Fields: []TabField{
			{
				Key: "enabled", Label: "Checkpoints", Type: typeBool, Default: d.Enabled,
				Help: "Keep each file the agent edits or writes as it was before, per prompt, for undo and redo.",
			},
			{
				Key: "tools", Label: "Tracked tools", Type: typeList, Default: d.Tools,
				Help: "Tools whose calls are checkpointed; each must name the file in its path argument.",
			},
		}}},
	}
}
