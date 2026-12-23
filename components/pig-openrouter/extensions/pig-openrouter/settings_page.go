package pigopenrouter

import (
	"github.com/8-six/piglin/extensions/pig-kit/settingspage"

	"github.com/8-six/piglin/extensions/pig-openrouter/internal/routing"
)

const (
	pageOrder  = 81 // after pig-quota's page
	mostNotice = 100
)

// settingsPage edits the file at path. The rules have a screen of their own.
func settingsPage(path string) settingspage.Tab {
	return settingspage.Tab{
		ID: "pig-openrouter", Title: "OpenRouter", Order: pageOrder, File: path,
		Note: "The routing rules are in /openrouter.",
		Groups: []settingspage.Group{{Title: "Account and providers", Fields: []settingspage.Field{
			{
				Key: "read", Label: "Read providers and account", Type: "bool", Default: true,
				Help: "Ask OpenRouter while one of its models is in use or /openrouter is open. Off asks nothing.",
			},
			{
				Key: "warnings", Label: "Warnings", Type: "bool", Default: true,
				Help: "Say when no provider passes your rules, one is failing, or the balance or key runs out.",
			},
			{
				Key: "lowBalance", Label: "Low balance", Type: "int", Min: 0, Max: mostNotice, Unit: "USD",
				Default: routing.DefaultLowBalance, Help: "The balance under which a warning shows.",
			},
		}}},
	}
}
