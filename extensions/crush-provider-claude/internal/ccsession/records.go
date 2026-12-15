package ccsession

import "encoding/json"

// Wire names the package matches in several places.
const (
	roleAssistant   = "assistant"
	typeAttachment  = "attachment"
	blockText       = "text"
	blockToolResult = "tool_result"
	blockToolUse    = "tool_use"
	roleUser        = "user"
)

// Field order in every struct below is the key order cc-session-io writes (chunk-7JUXR4CP.js: baseFields at 262-281,
// addUserMessage, addAssistantMessage, addAttachment), so encoding/json reproduces JSON.stringify output.

// Base holds the fields shared by user, assistant and attachment records.
type Base struct {
	UUID        string  `json:"uuid"`
	ParentUUID  *string `json:"parentUuid"`
	SessionID   string  `json:"sessionId"`
	Timestamp   string  `json:"timestamp"`
	IsSidechain bool    `json:"isSidechain"`
	Cwd         string  `json:"cwd"`
	UserType    string  `json:"userType"`
	Version     string  `json:"version"`
	GitBranch   string  `json:"gitBranch"`
	Slug        string  `json:"slug"`
	Entrypoint  string  `json:"entrypoint"`
}

// Message is an API-shaped message; Content is a string or a []Block.
type Message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// UserRecord is a "user" line.
type UserRecord struct {
	Type string `json:"type"`
	//nolint:embeddedstructfieldcheck // the field order follows the key order of the wire format
	Base
	Message Message `json:"message"`
}

// Usage is the zeroed token usage the library writes.
type Usage struct {
	InputTokens  int `json:"input_tokens"`  //nolint:tagliatelle // wire format of the Claude Code CLI
	OutputTokens int `json:"output_tokens"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

// AssistantMessage is the payload of an assistant record.
type AssistantMessage struct {
	ID           string  `json:"id"`
	Type         string  `json:"type"`
	Role         string  `json:"role"`
	Model        string  `json:"model"`
	Content      []Block `json:"content"`
	StopReason   string  `json:"stop_reason"`   //nolint:tagliatelle // wire format of the Claude Code CLI
	StopSequence *string `json:"stop_sequence"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Usage        Usage   `json:"usage"`
}

// AssistantRecord is an "assistant" line.
type AssistantRecord struct {
	Type string `json:"type"`
	//nolint:embeddedstructfieldcheck // the field order follows the key order of the wire format
	Base
	RequestID string           `json:"requestId"`
	Message   AssistantMessage `json:"message"`
}

// AttachmentRecord is an "attachment" line; the attachment precedes the base fields, as in addAttachment.
type AttachmentRecord struct {
	Type       string         `json:"type"`
	Attachment map[string]any `json:"attachment"`
	//nolint:embeddedstructfieldcheck // the field order follows the key order of the wire format
	Base
}

// ImportAttachment positions an attachment after the message at AfterIndex.
type ImportAttachment struct {
	AfterIndex int
	Attachment map[string]any
}

// RawRecord is a record read from disk and re-emitted verbatim.
type RawRecord = json.RawMessage

// Block is a content block: one of the *Block types below.
type Block interface{ blockType() string }

// TextBlock is a text content block.
type TextBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// ThinkingBlock is a thinking block with its signature.
type ThinkingBlock struct {
	Type      string `json:"type"`
	Thinking  string `json:"thinking"`
	Signature string `json:"signature"`
}

// ToolUseBlock is a tool_use block.
type ToolUseBlock struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Input any    `json:"input"`
}

// RawBlock is a tool_result block carried verbatim, key order included, as Claude Code recorded it (a rewrite reuses
// the block it sent, which a prompt-cache match depends on). It marshals as the bytes it holds.
type RawBlock json.RawMessage

// MarshalJSON returns the held bytes unchanged.
func (r RawBlock) MarshalJSON() ([]byte, error) { return json.RawMessage(r).MarshalJSON() }

// ToolResultBlock content is a string or a []Block.
type ToolResultBlock struct {
	Type      string `json:"type"`
	ToolUseID string `json:"tool_use_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Content   any    `json:"content"`
	IsError   bool   `json:"is_error,omitempty"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

// ImageSource is an image block's base64 data or URL.
type ImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type,omitempty"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Data      string `json:"data,omitempty"`
	URL       string `json:"url,omitempty"`
}

// ImageBlock is an image content block.
type ImageBlock struct {
	Type   string      `json:"type"`
	Source ImageSource `json:"source"`
}

func (RawBlock) blockType() string        { return blockToolResult }
func (TextBlock) blockType() string       { return blockText }
func (ThinkingBlock) blockType() string   { return "thinking" }
func (ToolUseBlock) blockType() string    { return blockToolUse }
func (ToolResultBlock) blockType() string { return blockToolResult }
func (ImageBlock) blockType() string      { return "image" }
