package pigquota

import (
	"github.com/8-six/truffle/extensions/pig-kit/settingspage"
)

// tabOrder places the Quota page among the settings tabs of a frontend that draws them.
const tabOrder = 80 // after the agents' and Claude Code's pages

// settingsPage is the /settings page that edits the file at path. Plain PiG draws no extension pages, so there the file
// is edited by hand.
func settingsPage(path string) settingspage.Tab {
	fetch := make([]settingspage.Field, 0, len(sources()))
	for _, src := range sources() {
		fetch = append(fetch, settingspage.Field{
			Key: src.key, Label: src.label, Type: "bool", Default: false,
			Help: "Allow reading the plan usage from " + src.label + " with its stored login.",
		})
	}

	return settingspage.Tab{
		ID: "pig-quota", Title: "Quota", Order: tabOrder, File: path,
		Note: "Saved to " + path + ". Applies from the next fetch.",
		Groups: []settingspage.Group{
			{Title: "Fetch usage from", Fields: fetch},
			{Title: "Display", Fields: []settingspage.Field{
				{
					Key: "minutes", Label: "Refresh", Type: "int", Min: 1, Max: maxMinutes, Unit: "min",
					Default: int(DefaultInterval.Minutes()), Help: "Time between two fetches of one provider.",
				},
				{
					Key: "statusLine", Label: "Status line", Type: "bool", Default: true,
					Help: "Show the current provider's windows in the status line.",
				},
			}},
		},
	}
}

const maxMinutes = 60
