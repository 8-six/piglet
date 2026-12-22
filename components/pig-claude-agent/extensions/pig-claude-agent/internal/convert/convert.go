// Package convert ports the pi-claude-bridge conversion helpers: pi messages to Anthropic messages, and the small
// formatters around them.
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
