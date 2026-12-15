package crushwebtools

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
	"github.com/8-six/pig-crush/extensions/crush-shared/webbus"
)

// Channels on the event bus. docs/ref/web-tools.md describes them; the web bus's own live in crush-shared/webbus.
const (
	// AskChannel carries an [Ask] from this extension to whoever ran the call itself, crush-provider-claude today.
	AskChannel = webbus.AskChannel
	// AnswerChannel carries the [Answer] to an [Ask].
	AnswerChannel = webbus.AnswerChannel
	// SettingsChannel carries the settings page, [settingspage.Channel].
	SettingsChannel = settingspage.Channel
	// SettingsRequest asks for the pages again, [settingspage.Request].
	SettingsRequest = settingspage.Request
)

// Tool names, shared with crush-provider-claude, which shows Claude Code's own WebSearch and WebFetch under them.
const (
	SearchTool = "web_search"
	FetchTool  = "web_fetch"
)

// Ask is the web bus's question, [webbus.Ask].
type Ask = webbus.Ask

// Answer is the web bus's reply, [webbus.Answer].
type Answer = webbus.Answer

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field
