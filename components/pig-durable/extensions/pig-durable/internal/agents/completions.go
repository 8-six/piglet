package agents

import (
	"context"
	"os"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/subcommand"

	"github.com/8-six/piglin/extensions/pig-durable/internal/mode"
	"github.com/8-six/piglin/extensions/pig-durable/internal/primary"
	"github.com/8-six/piglin/extensions/pig-durable/internal/worktree"
)

// subcommands are what /agent completes.
func (a *agents) subcommands() []subcommand.Command {
	return []subcommand.Command{
		{Name: modeCommand, Description: "Switch the mode; without a name, to the next one", Args: a.modeItems},
		{Name: stopCommand, Description: "Stop a running subagent", Args: a.runItems},
		{Name: backgroundCommand, Description: backgroundDescription},
		{Name: cleanCommand, Description: "Remove finished subagents' worktrees", Args: a.cleanItems},
		{Name: reloadCommand, Description: "Read the settings and mode files again"},
	}
}

func (a *agents) modeItems() ([]subcommand.Item, error) {
	modes := a.catalogNow().Primaries()
	items := make([]subcommand.Item, 0, len(modes)+1)

	items = append(items, subcommand.Item{Value: DefaultMode, Description: "Leave the current mode"})

	for _, m := range modes {
		if mode.Key(m.Name) != primary.Default {
			items = append(items, subcommand.Item{Value: m.Name, Description: m.Description})
		}
	}

	return items, nil
}

func (a *agents) runItems() ([]subcommand.Item, error) {
	var items []subcommand.Item

	for _, run := range a.registry.Snapshots() {
		if !run.Status.Finished() {
			items = append(items, subcommand.Item{Value: run.ID, Description: run.Mode + ": " + run.Prompt})
		}
	}

	return items, nil
}

func (a *agents) cleanItems() ([]subcommand.Item, error) {
	items := []subcommand.Item{{Value: cleanAll, Description: "Remove all finished worktrees"}}

	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}

	trees, err := worktree.List(context.Background(), cwd)
	if err != nil {
		return nil, err
	}

	for _, tree := range trees {
		if run, ok := a.registry.Get(tree.ID); ok && !run.Snapshot().Status.Finished() {
			continue
		}

		items = append(items, subcommand.Item{Value: tree.ID, Description: tree.Branch})
	}

	return items, nil
}

func modeNames(modes []mode.Mode) string {
	names := make([]string, len(modes))

	for i, m := range modes {
		names[i] = m.Name
	}

	return strings.Join(names, ", ")
}
