package convert

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/ccsession"
)

// FormatProjectContext formats the context files Pi loaded, in Pi's order, so Claude receives the same instructions Pi
// applies.
func FormatProjectContext(files []map[string]any) (string, bool) {
	if len(files) == 0 {
		return "", false
	}

	var prompt strings.Builder

	_, _ = prompt.WriteString("<project_context>\n\nProject-specific instructions and guidelines:\n\n")

	for _, f := range files {
		_, _ = prompt.WriteString(
			`<project_instructions path="` + str(f["path"]) + "\">\n" + str(f["content"]) + "\n</project_instructions>\n\n",
		)
	}

	_, _ = prompt.WriteString("</project_context>")

	return prompt.String(), true
}

// Claude Code expands an `@file` mention itself and writes the expansion as an attachment record pi never sees, so a
// rebuild from pi's history would keep the prompt text but lose the file.
const contentBearingAttachment = "file"

// CarriedAttachment is an attachment plus where its parent prompt sits.
type CarriedAttachment struct {
	Attachment map[string]any
	// UserOrdinal is the parent's position among the text-bearing user records.
	UserOrdinal int
	// Text is that record's text, to verify the ordinal still points at the same turn.
	Text string
}

// userPromptText is the text of a user record holding a prompt, as opposed to one holding tool results.
func userPromptText(record map[string]any) (string, bool) {
	if record[fieldType] != roleUser {
		return "", false
	}

	message, _ := record["message"].(map[string]any)

	return promptText(message["content"])
}

func promptText(content any) (string, bool) {
	blocks, _ := flatBlocks(content)
	for _, b := range blocks {
		if b.Type == blockToolResult {
			return "", false
		}
	}

	text := MessageContentToText(content)

	return text, text != ""
}

// CollectCarriedAttachments finds the content-bearing attachments in a session, each tagged with its parent's ordinal
// among the prompts.
func CollectCarriedAttachments(records []ccsession.RawRecord) []CarriedAttachment {
	ordinalOf := map[string]int{}
	textOf := map[string]string{}
	ordinal := 0

	var carried []CarriedAttachment

	for _, raw := range records {
		var record map[string]any
		if json.Unmarshal(raw, &record) != nil {
			continue
		}

		uuid := str(record["uuid"])
		if text, ok := userPromptText(record); ok {
			ordinalOf[uuid], textOf[uuid] = ordinal, text
			ordinal++

			continue
		}

		if record[fieldType] != "attachment" {
			continue
		}

		parent, isString := record["parentUuid"].(string)
		if !isString {
			continue
		}

		inherited, known := ordinalOf[parent]
		if !known {
			continue
		}

		ordinalOf[uuid], textOf[uuid] = inherited, textOf[parent]

		attachment, _ := record["attachment"].(map[string]any)
		if attachment == nil || attachment[fieldType] != contentBearingAttachment {
			continue
		}

		carried = append(carried, CarriedAttachment{Attachment: attachment, UserOrdinal: inherited, Text: textOf[parent]})
	}

	return carried
}

// PlaceCarriedAttachments resolves each carried attachment to an index in msgs, the messages after conversion and
// repair (repair is idempotent, so the indices stay valid through ImportMessages).
func PlaceCarriedAttachments(
	carried []CarriedAttachment, msgs []ccsession.Message,
) (attachments []ccsession.ImportAttachment, skipped []string) {
	type prompt struct {
		index int
		text  string
	}

	var prompts []prompt

	for i, msg := range msgs {
		if msg.Role != roleUser {
			continue
		}

		if text, ok := promptText(msg.Content); ok {
			prompts = append(prompts, prompt{i, text})
		}
	}

	for _, item := range carried {
		name := fmt.Sprint(item.Attachment[fieldType])
		if f, ok := item.Attachment["filename"]; ok && f != nil {
			name = fmt.Sprint(f)
		}

		if item.UserOrdinal >= len(prompts) {
			skipped = append(skipped, fmt.Sprintf("%s: prompt #%d is no longer in history", name, item.UserOrdinal))

			continue
		}

		candidate := prompts[item.UserOrdinal]
		if candidate.text != item.Text {
			skipped = append(skipped, fmt.Sprintf("%s: prompt #%d changed", name, item.UserOrdinal))

			continue
		}

		attachments = append(
			attachments, ccsession.ImportAttachment{AfterIndex: candidate.index, Attachment: item.Attachment},
		)
	}

	return attachments, skipped
}
