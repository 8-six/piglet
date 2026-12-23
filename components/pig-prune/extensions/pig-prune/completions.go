package pigprune

import (
	"github.com/8-six/piglin/extensions/pig-kit/subcommand"

	"github.com/8-six/piglin/extensions/pig-prune/internal/engine"
)

// subcommands are what /prune completes.
func subcommands(p *engine.State) []subcommand.Command {
	return []subcommand.Command{
		{Name: "now", Description: "Prune on the next request"},
		{Name: "on", Description: "Enable pruning"},
		{Name: "off", Description: "Pause pruning"},
		{Name: resultsArg, Description: "Show the pruned results"},
		{Name: restoreArg, Description: "Restore a pruned result", Args: func() ([]subcommand.Item, error) {
			pruned := p.Pruned()
			items := make([]subcommand.Item, len(pruned))

			for i, call := range pruned {
				items[i] = subcommand.Item{Value: call.ID, Description: callText(call)}
			}

			return items, nil
		}},
		{Name: "hand", Description: "Prune one result by its call ID", Args: subcommand.Free},
		{Name: "status", Description: "Show pruning, cache and settings status"},
		{Name: "stats", Description: "Show cumulative pruning statistics"},
		{Name: "set", Description: "Change a setting: <key> <value>", Args: subcommand.Free},
		{Name: "reload", Description: "Read the settings files again"},
	}
}
