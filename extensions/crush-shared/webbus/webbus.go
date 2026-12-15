// Package webbus is the protocol of the web tools' event bus: crush-web-tools asks whether a provider already ran a
// web_search or web_fetch call, and crush-provider-claude answers for the calls Claude Code ran itself. Both sides use
// these types, so the two cannot drift apart. docs/ref/web-tools.md describes the exchange.
package webbus

// The bus channels.
const (
	// AskChannel carries an [Ask] from crush-web-tools to whoever may have run the call itself.
	AskChannel = "pig-crush:web:ask"
	// AnswerChannel carries the [Answer]s to an [Ask].
	AnswerChannel = "pig-crush:web:answer"
)

// Ask asks whether a call was already run by the provider, as Claude Code runs its own web tools.
type Ask struct {
	// ToolCallID is the call's ID.
	ToolCallID string `json:"toolCallId"`
}

// Answer replies to an [Ask] at once: Handled false when the provider did not run the call, and crush-web-tools then
// runs it itself; Handled and Pending when it runs it, followed by a second Answer with the result.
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
