package crushcacheawareprune

import (
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-cache-aware-prune/internal/engine"
)

func pruneCompletions(prefix string) ([]sdk.AutocompleteItem, error) {
	options := engine.Completions(prefix)

	items := make([]sdk.AutocompleteItem, 0, len(options))
	for _, item := range options {
		items = append(items, sdk.AutocompleteItem{Value: item.Value, Description: item.Description})
	}

	return items, nil
}
