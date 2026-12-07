package crushwebtools

// Channels on the event bus. docs/web-tools.md describes them.
const (
	// AskChannel carries an [Ask] from this extension to whoever ran the call itself, crush-claude-agent today.
	AskChannel = "pig-crush:web:ask"
	// AnswerChannel carries the [Answer] to an [Ask].
	AnswerChannel = "pig-crush:web:answer"
	// SettingsChannel carries settings pages to the live file.
	SettingsChannel = "pig-crush:settings"
	// SettingsRequest requests the settings pages again.
	SettingsRequest = "pig-crush:settings:request"
)

// Tool names, shared with crush-claude-agent, which shows Claude Code's own WebSearch and WebFetch under them.
const (
	SearchTool = "web_search"
	FetchTool  = "web_fetch"
)

// Ask asks whether a call was already run by the provider, as Claude Code runs its own web tools.
type Ask struct {
	// ToolCallID is the call's ID.
	ToolCallID string `json:"toolCallId"`
}

// Answer replies to an [Ask] at once: Handled false when the provider did not run the call, and the extension then runs
// it itself; Handled and Pending when it runs it, followed by a second Answer with the result.
type Answer struct {
	// ToolCallID is the call's ID.
	ToolCallID string `json:"toolCallId"`
	// Handled reports that the provider ran the call.
	Handled bool `json:"handled"`
	// Pending reports that the result follows in another Answer.
	Pending bool `json:"pending,omitempty"`
	// Text is the call's result.
	Text string `json:"text,omitempty"`
	// IsError reports a failed call.
	IsError bool `json:"isError,omitempty"`
}

// Tab is the settings page's schema, as every pig-crush extension publishes it.
type Tab struct {
	// ID identifies the page.
	ID string `json:"id"`
	// Title names the page.
	Title string `json:"title"`
	// Order places the page among settings tabs.
	Order int `json:"order"`
	// File names the settings file.
	File string `json:"file"`
	// Note explains how the settings apply.
	Note string `json:"note,omitempty"`
	// Groups holds the settings groups.
	Groups []TabGroup `json:"groups"`
}

// TabGroup is a titled group of fields.
type TabGroup struct {
	// Title names the group.
	Title string `json:"title"`
	// Fields holds the settings in the group.
	Fields []TabField `json:"fields"`
}

// TabField is one setting. Type is "bool", "int" or "string".
type TabField struct {
	// Key names the setting in the file.
	Key string `json:"key"`
	// Label describes the setting.
	Label string `json:"label"`
	// Help explains the setting.
	Help string `json:"help"`
	// Type selects the field editor.
	Type string `json:"type"`
	// Min and Max bound a number.
	Min int `json:"min,omitempty"`
	Max int `json:"max,omitempty"`
	// Default is the value used when the setting is absent.
	Default any `json:"default"`
}
