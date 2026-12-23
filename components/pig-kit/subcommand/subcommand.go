// Package subcommand completes the arguments of a slash command that has subcommands, such as "/bg stop <id>".
package subcommand

import (
	"slices"
	"strings"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Command is one subcommand. Args lists what may follow its name and is nil when nothing does.
type Command struct {
	Name, Description string
	Args              func() ([]Item, error)
}

// Item is a value that may follow a subcommand.
type Item struct {
	Value, Description string
}

// Free is the Args of a subcommand followed by text that cannot be listed.
func Free() ([]Item, error) { return nil, nil }

// Fixed is the Args of a subcommand followed by one of the words, which need no description.
func Fixed(words ...string) func() ([]Item, error) {
	return func() ([]Item, error) {
		items := make([]Item, len(words))
		for i, word := range words {
			items[i].Value = word
		}

		return items, nil
	}
}

// Split separates the subcommand from what follows it.
func Split(args string) (name, rest string) {
	name, rest, _ = strings.Cut(strings.TrimSpace(args), " ")

	return name, strings.TrimSpace(rest)
}

// Completions offers the commands, and after the name of one its Args. For an argument typed in full nothing is
// offered, not even a longer one, so enter runs the command. A name that takes arguments ends in a space.
func Completions(commands []Command) sdk.ArgumentCompletionsFunc {
	return func(prefix string) ([]sdk.AutocompleteItem, error) {
		name, rest, after := strings.Cut(prefix, " ")
		if !after {
			return matchCommands(commands, name), nil
		}

		i := slices.IndexFunc(commands, func(c Command) bool { return c.Name == name })
		if i < 0 || commands[i].Args == nil {
			return nil, nil
		}

		items, err := commands[i].Args()
		if err != nil {
			return nil, err
		}

		if slices.ContainsFunc(items, func(item Item) bool { return strings.EqualFold(item.Value, rest) }) {
			return nil, nil
		}

		var out []sdk.AutocompleteItem

		for _, item := range items {
			if begins(item.Value, rest) {
				out = append(out, sdk.AutocompleteItem{
					Value: name + " " + item.Value, Label: item.Value, Description: item.Description,
				})
			}
		}

		return out, nil
	}
}

func matchCommands(commands []Command, prefix string) []sdk.AutocompleteItem {
	var out []sdk.AutocompleteItem

	for _, c := range commands {
		if !begins(c.Name, prefix) {
			continue
		}

		item := sdk.AutocompleteItem{Value: c.Name, Label: c.Name, Description: c.Description}
		if c.Args != nil {
			item.Value += " "
		}

		out = append(out, item)
	}

	return out
}

// begins reports whether value goes on after prefix, ignoring case.
func begins(value, prefix string) bool {
	value, prefix = strings.ToLower(value), strings.ToLower(prefix)

	return value != prefix && strings.HasPrefix(value, prefix)
}
