package bridge

import "errors"

// Static causes of bridge failures. Callers wrap them with the detail that varies and test them with errors.Is.
var (
	errNoSessionHeader = errors.New("no session header")
	errInternal        = errors.New("claude bridge internal error")
	errQueryEnded      = errors.New("query ended")
	//nolint:staticcheck // error text kept as the reference words it
	errOperationAborted  = errors.New("Operation aborted")
	errConversationEdit  = errors.New("conversation rewritten")
	errSummaryMessages   = errors.New("isolatedStreamFn: expected exactly 1 user message")
	errSummaryPrompt     = errors.New("isolatedStreamFn: summarization prompt is empty")
	errPromptContent     = errors.New("extractUserPromptBlocks: user message content must be a string or block array")
	errSDKServerNotFound = errors.New("SDK MCP server not found")
	errTurnNotReset      = errors.New("turnBlocks accessed before resetTurnState")
	errPromptStream      = errors.New("prompt stream failed")
	errSessionCut        = errors.New("invalid session cut count")
	errBoundaryAbsent    = errors.New("absent from the transcript")
	errNullBoundary      = errors.New("cannot resolve a null or empty session boundary")
	errCutLaterContent   = errors.New("session cut includes later pi content")
	errEmptyKey          = errors.New("must be a non-empty string")
	errOneOffPrompt      = errors.New("runIsolatedSummary: one-off summary without a user prompt (last message is " +
		"not user?)")
)
