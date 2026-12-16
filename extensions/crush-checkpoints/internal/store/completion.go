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
	prefix = strings.ToLower(prefix)
	//nolint:gocritic // The typed text is the prefix of the candidate.
	if strings.ContainsAny(prefix, " \t\n\r") || prefix == "force" || !strings.HasPrefix("force", prefix) {
		return nil
	}

	return []Completion{{Value: "force", Description: "Skip the changed-since check"}}
}

// RestoreCompletions offers live turn IDs and then the optional force argument.
func RestoreCompletions(prefix string, turns []TurnInfo) []Completion {
	id, rest, hasSpace := strings.Cut(prefix, " ")
	if !hasSpace {
		return turnCompletions(id, turns)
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

// turnCompletions offers the turns whose number starts with id, other than one the user already typed in full.
func turnCompletions(id string, turns []TurnInfo) []Completion {
	number := strings.TrimPrefix(strings.ToLower(id), "#")

	var out []Completion

	for _, turn := range turns {
		value := strconv.Itoa(turn.ID)
		if !strings.HasPrefix(value, number) {
			continue
		}

		if strings.HasPrefix(id, "#") {
			value = "#" + value
		}

		if strings.EqualFold(value, id) {
			continue
		}

		out = append(out, Completion{Value: value, Description: turn.Label})
	}

	return out
}
