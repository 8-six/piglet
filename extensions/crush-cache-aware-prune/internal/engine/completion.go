package engine

import "strings"

const pruneOff = "off"

// Completion describes an argument offered for /prune.
type Completion struct {
	Value       string
	Description string
}

// Completions returns the subcommands matching the unfinished argument.
func Completions(prefix string) []Completion {
	if strings.ContainsAny(prefix, " \t\n\r") {
		return nil
	}

	options := []Completion{{"now", "Prune on the next request"}, {"on", "Enable pruning"}, {pruneOff, "Pause pruning"}}

	var out []Completion

	for _, option := range options {
		if strings.HasPrefix(option.Value, strings.ToLower(prefix)) {
			out = append(out, option)
		}
	}

	return out
}
