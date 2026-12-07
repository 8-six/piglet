package store

import (
	"strconv"
	"strings"
)

// Completion describes an argument offered for a checkpoint command.
type Completion struct {
	// Value is the text inserted by completion.
	Value string
	// Description explains the offered argument.
	Description string
}

// ForceCompletions offers force while its single argument is unfinished.
func ForceCompletions(prefix string) []Completion {
	//nolint:gocritic // The typed text is the prefix of the candidate.
	if strings.ContainsAny(prefix, " \t\n\r") || !strings.HasPrefix("force", strings.ToLower(prefix)) {
		return nil
	}

	return []Completion{{Value: "force", Description: "Skip the changed-since check"}}
}

// RestoreCompletions offers live turn IDs and then the optional force argument.
func RestoreCompletions(prefix string, turns []TurnInfo) []Completion {
	id, rest, hasSpace := strings.Cut(prefix, " ")
	if !hasSpace {
		var out []Completion

		for _, turn := range turns {
			value := strconv.Itoa(turn.ID)
			if strings.HasPrefix(value, strings.TrimPrefix(strings.ToLower(id), "#")) {
				if strings.HasPrefix(id, "#") {
					value = "#" + value
				}

				out = append(out, Completion{Value: value, Description: turn.Label})
			}
		}

		return out
	}

	valid := false

	for _, turn := range turns {
		if strings.TrimPrefix(id, "#") == strconv.Itoa(turn.ID) {
			valid = true

			break
		}
	}

	if !valid {
		return nil
	}

	options := ForceCompletions(rest)
	for i := range options {
		options[i].Value = id + " " + options[i].Value
	}

	return options
}
