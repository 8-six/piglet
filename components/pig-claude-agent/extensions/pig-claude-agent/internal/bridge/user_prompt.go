package bridge

import (
	"fmt"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/convert"
)

// extractUserPrompt is the current user turn as text.
func extractUserPrompt(messages []map[string]any) string {
	turn := messages[turnStart(messages):]
	if len(turn) == 0 {
		return ""
	}

	var parts []string

	for _, m := range turn {
		text, isString := m[keyContent].(string)
		if !isString {
			text = convert.MessageContentToText(m[keyContent])
		}

		if text != "" {
			parts = append(parts, text)
		}
	}

	return strings.Join(parts, "\n")
}

// extractUserPromptBlocks is the current user turn as content blocks, or nil when it has no image (the caller falls
// back to the text prompt).
func (b *Bridge) extractUserPromptBlocks(messages []map[string]any) ([]any, error) {
	turn := messages[turnStart(messages):]
	if len(turn) == 0 {
		return nil, nil
	}

	hasImage := false
	blocks := []any{}

	for _, m := range turn {
		content, err := userContentBlocks(m[keyContent])
		if err != nil {
			return nil, err
		}

		for _, raw := range content {
			block, isImage := b.promptBlock(obj(raw))
			if block == nil {
				continue
			}

			hasImage = hasImage || isImage

			blocks = append(blocks, block)
		}
	}

	types := make([]string, len(blocks))
	for i, blk := range blocks {
		types[i] = str(obj(blk)[keyType])
	}

	b.debugf(
		"extractUserPromptBlocks: %d msgs in turn, %d blocks, types=%s", len(turn), len(blocks), strings.Join(types, ","),
	)

	if !hasImage {
		return nil, nil
	}

	return blocks, nil
}

// userContentBlocks normalises a user message's content, a string or a block array, to blocks.
func userContentBlocks(content any) ([]any, error) {
	switch c := content.(type) {
	case string:
		return []any{map[string]any{keyType: kindText, kindText: c}}, nil
	case []any:
		return c, nil
	default:
		// Off-type content violates the contract: fail rather than degrade, and name the shape, since the cause is
		// almost always another extension.
		return nil, fmt.Errorf("%w, got %T — likely a malformed message from another extension", errPromptContent, content)
	}
}

// steerBlocks is the trailing user turn as content blocks, nil when there is none.
func (b *Bridge) steerBlocks(messages []map[string]any) ([]any, error) {
	blocks, err := b.extractUserPromptBlocks(messages)
	if err != nil || blocks != nil {
		return blocks, err
	}

	if text := extractUserPrompt(messages); text != "" {
		return []any{map[string]any{keyType: kindText, kindText: text}}, nil
	}

	return nil, nil
}

// The prompts a continuation query opens with: the pi turn goes on, but its last message is a tool result rather than a
// prompt, and Claude Code cannot resume a session without one.
const (
	continueAfterRewritePrompt = "[Your context was compacted. What precedes this is a summary plus the most recent " +
		"messages, " +
		"ending with the tool result you were waiting for. Continue the task from there.]"
	continueAfterResumePrompt = "[Your session was interrupted and resumed. What precedes this ends with the tool " +
		"result " +
		"you were waiting for. Continue the task from there.]"
	discardedQueryReason = "Context changed; this query was discarded."
)

// promptBlock converts one content block to the SDK's, nil when it carries nothing to send.
func (b *Bridge) promptBlock(block map[string]any) (converted map[string]any, isImage bool) {
	switch block[keyType] {
	case kindText:
		text := str(block[kindText])
		if text == "" {
			return nil, false
		}

		return map[string]any{keyType: kindText, kindText: text}, false
	case "image":
		data, mime := str(block["data"]), str(block["mimeType"])
		if data == "" || mime == "" {
			b.debugf("image block missing data or mimeType, skipping")

			return nil, false
		}

		b.debugf("image block: mimeType=%s, data length=%d", mime, len(data))

		return map[string]any{
			keyType: "image", "source": map[string]any{keyType: "base64", "media_type": mime, "data": data},
		}, true
	default:
		return nil, false
	}
}
