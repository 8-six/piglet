package crushagents

import (
	"context"
	"os"

	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/completion"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/worktree"
)

func commandCompletion(a *agents, command string) sdk.ArgumentCompletionsFunc {
	return func(prefix string) ([]sdk.AutocompleteItem, error) {
		items, err := a.completionItems(command)
		if err != nil {
			return nil, err
		}

		result := make([]sdk.AutocompleteItem, 0, len(items))
		for _, item := range completion.Filter(prefix, items) {
			result = append(result, sdk.AutocompleteItem{Value: item.Value, Description: item.Description})
		}

		return result, nil
	}
}

func (a *agents) completionItems(command string) ([]completion.Item, error) {
	switch command {
	case SwitchCommand:
		modes := a.catalogNow().Primaries()
		items := make([]completion.Item, 0, len(modes)+1)

		items = append(items, completion.Item{Value: "default", Description: "Leave the current mode"})
		for _, mode := range modes {
			items = append(items, completion.Item{Value: mode.Name, Description: mode.Description})
		}

		return items, nil
	case StopCommand:
		var items []completion.Item

		for _, run := range a.registry.Snapshots() {
			if !run.Status.Finished() {
				items = append(items, completion.Item{Value: run.ID, Description: run.Mode + ": " + run.Prompt})
			}
		}

		return items, nil
	case CleanCommand:
		return a.cleanCompletion()
	default:
		return nil, nil
	}
}

func (a *agents) cleanCompletion() ([]completion.Item, error) {
	items := []completion.Item{{Value: cleanAll, Description: "Remove all finished worktrees"}}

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

		items = append(items, completion.Item{Value: tree.ID, Description: tree.Branch})
	}

	return items, nil
}
