package crushcheckpoints

import (
	"github.com/MichaelKinsy/PiG/extensions/sdk"

	"github.com/8-six/pig-crush/extensions/crush-checkpoints/internal/store"
)

func forceCompletions(prefix string) ([]sdk.AutocompleteItem, error) {
	return completionItems(store.ForceCompletions(prefix)), nil
}

func restoreCompletions(c *checkpoints) sdk.ArgumentCompletionsFunc {
	return func(prefix string) ([]sdk.AutocompleteItem, error) {
		var turns []store.TurnInfo
		if st := c.current(); st != nil {
			turns = st.Summary().Turns
		}

		return completionItems(store.RestoreCompletions(prefix, turns)), nil
	}
}

func completionItems(options []store.Completion) []sdk.AutocompleteItem {
	items := make([]sdk.AutocompleteItem, 0, len(options))
	for _, option := range options {
		items = append(items, sdk.AutocompleteItem{Value: option.Value, Description: option.Description})
	}

	return items
}
