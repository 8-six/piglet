// Package completion filters command arguments without depending on the SDK.
package completion

import "strings"

// Item describes a command argument and its explanation.
type Item struct {
	Value, Description string
}

// Filter returns items whose values start with the argument prefix, ignoring case.
func Filter(prefix string, items []Item) []Item {
	prefix = strings.ToLower(strings.TrimSpace(prefix))

	var result []Item

	for _, item := range items {
		if strings.HasPrefix(strings.ToLower(item.Value), prefix) {
			result = append(result, item)
		}
	}

	return result
}
