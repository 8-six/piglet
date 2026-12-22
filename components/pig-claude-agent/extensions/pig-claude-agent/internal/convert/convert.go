// Package convert converts PiG messages to Anthropic messages.
package convert

// Wire names the package matches in several places.
const (
	fieldType       = "type"
	roleAssistant   = "assistant"
	blockImage      = "image"
	roleSystem      = "system"
	blockText       = "text"
	blockToolResult = "tool_result"
	roleUser        = "user"
)

// ProviderID is the PiG provider the bridge registers.
const ProviderID = "claude"
