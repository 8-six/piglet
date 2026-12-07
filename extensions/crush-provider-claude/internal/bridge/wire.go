package bridge

// Frame and message kinds, the values of a "type" or "role" field.
const (
	kindUser         = "user"
	kindAssistant    = "assistant"
	kindResult       = "result"
	kindStreamEvent  = "stream_event"
	kindError        = "error"
	kindText         = "text"
	kindThinking     = "thinking"
	kindToolUse      = "tool_use"
	kindToolUseCamel = "toolUse"
	kindToolCall     = "toolCall"
	kindToolResult   = "toolResult"
)

// Field names that recur across frames, messages and usage tables.
const (
	keyType              = "type"
	keyReason            = "reason"
	keyDelta             = "delta"
	keyContent           = "content"
	keyModel             = "model"
	keyMessage           = "message"
	keyInput             = "input"
	keyOutput            = "output"
	keyCacheRead         = "cacheRead"
	keyCacheWrite        = "cacheWrite"
	keyArguments         = "arguments"
	keyThinkingSignature = "thinkingSignature"
	keyPath              = "path"
	keyCwd               = "cwd"
	keyCCSessionID       = "ccSessionId"
	keyFilePath          = "file_path"
	keyPromptDigest      = "promptDigest"
	keyName              = "name"
)

// Stop reasons, result subtypes and other values that recur.
const (
	stopAborted    = "aborted"
	stopLength     = "length"
	stopStop       = "stop"
	valueNone      = "none"
	valueUnknown   = "unknown"
	modelSynthetic = "<synthetic>"
	subtypeOK      = "success"
	eventDone      = "done"
	effortMax      = "max"
	effortHigh     = "high"
	effortLow      = "low"
	effortMedium   = "medium"
)

// Names of the rate-limit windows and their labels.
const (
	windowFiveHour = "five_hour"
	windowSevenDay = "seven_day"
	labelWeekly    = "Weekly"
)
