package pigprune

import (
	"github.com/Pi-in-Go/PiG/extensions/sdk"

	"github.com/8-six/truffle/extensions/pig-prune/internal/engine"
)

func pruneCompletions(prefix string) ([]sdk.AutocompleteItem, error) {
	options := engine.Completions(prefix)

	items := make([]sdk.AutocompleteItem, 0, len(options))
	for _, item := range options {
		items = append(items, sdk.AutocompleteItem{Value: item.Value, Description: item.Description})
	}

	return items, nil
}
