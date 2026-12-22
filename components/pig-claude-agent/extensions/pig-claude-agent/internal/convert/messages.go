package convert

import (
	"encoding/json"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
)

// PiMessages converts a pi message array to Anthropic messages.
func PiMessages( //nolint:cyclop,funlen,gocognit,revive
	messages []map[string]any, custom map[string]string, recorded map[string]json.RawMessage,
) (anthropic []ccsession.Message, sanitizedIDs map[string]string, origins [][]int, err error) {
	anthropic = []ccsession.Message{}
	origins = [][]int{}
	sanitizedIDs = map[string]string{}
	appendMsg := func(m ccsession.Message, index int) {
		anthropic = append(anthropic, m)
		origins = append(origins, []int{index})
	}
	sanitize := func(id string) string {
		if existing := sanitizedIDs[id]; existing != "" {
			return existing
		}

		clean := SanitizeToolID(id)
		sanitizedIDs[id] = clean

		return clean
	}
	// The user message collecting this assistant turn's tool results and the index of the assistant message it follows;
	// both reset at every assistant message that is kept.
	turnResultsIdx, turnAssistantIdx := -1, -1

	var turnResults []ccsession.Block

	for piIndex, msg := range messages {
		switch msg["role"] {
		case roleUser:
			appendMsg(ccsession.Message{Role: roleUser, Content: userContent(msg["content"])}, piIndex)
		case roleAssistant:
			var content []map[string]any

			switch c := msg["content"].(type) {
			case []map[string]any:
				content = c
			case []any:
				for _, raw := range c {
					block, _ := raw.(map[string]any)
					content = append(content, block)
				}
			default:
			}

			blocks := []ccsession.Block{}

			for _, block := range content {
				//nolint:revive // the shape follows the reference
				switch typ, _ := block[fieldType].(string); {
				case typ == blockText && str(block[blockText]) != "":
					blocks = append(blocks, ccsession.TextBlock{Type: blockText, Text: str(block[blockText])})
				case typ == "thinking":
					// Only replay thinking Claude Code itself produced: a signature minted by any other provider is not
					// ours to hand back, and Anthropic rejects ones it cannot verify.
					if sig := str(block["thinkingSignature"]); msg["provider"] == ProviderID && sig != "" {
						blocks = append(
							blocks, ccsession.ThinkingBlock{Type: "thinking", Thinking: str(block["thinking"]), Signature: sig},
						)
					}
				case typ == "toolCall":
					input := block["arguments"]
					if input == nil {
						input = map[string]any{}
					}

					name, err := MapPiToolNameToSdk(str(block["name"]), custom)
					if err != nil {
						return nil, nil, nil, err
					}

					blocks = append(
						blocks, ccsession.ToolUseBlock{Type: "tool_use", ID: sanitize(str(block["id"])), Name: name, Input: input},
					)
				}
			}
			// A turn aborted before anything streamed carries no content at all.
			if len(content) == 0 {
				continue
			}
			// Blocks were present but every one was filtered; empty content is
			// rejected by the API and dropping the message would break tool pairing.
			if len(blocks) == 0 {
				blocks = append(blocks, ccsession.TextBlock{Type: blockText, Text: "[incompatible content omitted]"})
			}

			//nolint:prealloc // the slice is reset here, and it grows in a later case, not in a loop
			turnResultsIdx, turnResults = -1, nil
			turnAssistantIdx = len(anthropic)

			appendMsg(ccsession.Message{Role: roleAssistant, Content: blocks}, piIndex)
		case "toolResult":
			// Pi records one message per tool result, but the repair only pairs results sharing the user message
			// directly after their assistant message.
			id := sanitize(str(msg["toolCallId"]))

			var block ccsession.Block
			if raw, ok := recorded[str(msg["toolCallId"])]; ok {
				block = ccsession.RawBlock(raw)
			} else {
				content, err := nonEmptyToolResultContent(msg, custom)
				if err != nil {
					return nil, nil, nil, err
				}

				isError, _ := msg["isError"].(bool)
				block = ccsession.ToolResultBlock{Type: blockToolResult, ToolUseID: id, Content: content, IsError: isError}
			}

			turnResults = append(turnResults, block)
			if turnResultsIdx >= 0 {
				anthropic[turnResultsIdx].Content = turnResults
				origins[turnResultsIdx] = append(origins[turnResultsIdx], piIndex)

				continue
			}

			results := ccsession.Message{Role: roleUser, Content: turnResults}
			// A result with no assistant message before it is malformed history;
			// appending keeps it in order for the repair to discard.
			turnResultsIdx = len(anthropic)
			if turnAssistantIdx >= 0 {
				turnResultsIdx = turnAssistantIdx + 1
			}

			anthropic = append(anthropic, ccsession.Message{})
			copy(anthropic[turnResultsIdx+1:], anthropic[turnResultsIdx:])
			anthropic[turnResultsIdx] = results

			origins = append(origins, nil)
			copy(origins[turnResultsIdx+1:], origins[turnResultsIdx:])
			origins[turnResultsIdx] = []int{piIndex}
		default:
		}
	}

	return anthropic, sanitizedIDs, origins, nil
}

func userContent(content any) any {
	if s, ok := content.(string); ok {
		if s == "" {
			return "[empty]"
		}

		return s
	}

	blocks, isArray := flatBlocks(content)
	if !isArray {
		return "[empty]"
	}

	parts := []ccsession.Block{}

	for _, b := range blocks {
		if b.Type == blockText && b.Text != "" {
			parts = append(parts, ccsession.TextBlock{Type: blockText, Text: b.Text})
		} else if b.Type == blockImage && b.Data != "" && b.MimeType != "" {
			parts = append(parts, base64Image(b.MimeType, b.Data))
		}
	}

	if len(parts) == 0 {
		return "[image]"
	}

	return parts
}

// maxBMPRune is the last rune JavaScript holds in one UTF-16 unit.
const maxBMPRune = 0xFFFF
