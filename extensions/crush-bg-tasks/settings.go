package crushbash

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-bg-tasks/internal/settings"
)

const (
	bashTabOrder         = 70
	maxKeptJobs          = 200
	maxForegroundSeconds = 300
)

// announcer publishes the settings page for the frontend, and again whenever the frontend asks for the pages.
func announcer() func(sdk.Context) {
	var pages settingspage.Announcer

	return func(ctx sdk.Context) {
		dir, err := sdk.AgentDir()
		if err != nil || dir == "" {
			return
		}

		page := settingsPage(dir)

		pages.Announce(ctx, page)
	}
}

// settingsPage is the page the frontend draws for this extension's settings file in the agent directory dir.
func settingsPage(dir string) Tab {
	return Tab{
		ID: "crush-bg-tasks", Title: "Background tasks", Order: bashTabOrder, File: settings.GlobalPath(dir),
		Note: "Applies to the next command. A project .pi/crush-bg-tasks.json may only lower the foreground timeout.",
		Groups: []TabGroup{{Title: "Background tasks", Fields: []TabField{
			{
				Key: "foregroundTimeout", Label: "Foreground timeout", Type: "int", Min: 1, Max: maxForegroundSeconds,
				Default: settings.Defaults().ForegroundTimeout,
				Help:    "Seconds before a foreground command is promoted or stopped.",
			},
			{
				Key: "notifyTurn", Label: "Start a turn on completion", Type: "bool", Default: true,
				Help: "Start an agent turn when a background command finishes.",
			},
			{
				Key: "keepFinished", Label: "Finished jobs kept", Type: "int", Min: 1, Max: maxKeptJobs,
				Default: settings.Defaults().KeepFinished,
				Help:    "Number of finished jobs retained.",
			},
		}}},
	}
}
