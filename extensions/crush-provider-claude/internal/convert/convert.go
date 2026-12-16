// Package convert ports the pi-claude-bridge conversion helpers: pi messages to Anthropic messages, and the small
// formatters around them.
package convert

import (
	"cmp"
	"encoding/json"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccsession"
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

var unsafeToolIDChars = regexp.MustCompile(`[^a-zA-Z0-9_-]`)

// SanitizeToolID replaces every character the API rejects in a tool id with "_".
func SanitizeToolID(id string) string {
	return unsafeToolIDChars.ReplaceAllStringFunc(id, func(c string) string {
		if []rune(c)[0] > maxBMPRune {
			return "__"
		}

		return "_"
	})
}

// MapPiToolNameToSdk names a pi tool as a rebuilt transcript has to call it.
func MapPiToolNameToSdk(name string, custom map[string]string) (string, error) {
	if name == "" {
		return "", nil
	}

	normalized := strings.ToLower(name)
	if strings.HasPrefix(normalized, MCPToolPrefix) {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return "", fmt.Errorf("mapPiToolNameToSdk: %q is already an SDK tool name — pi history holds pi tool names", name)
	}

	if sdk, ok := custom[name]; ok {
		return sdk, nil
	}

	if sdk, ok := custom[normalized]; ok {
		return sdk, nil
	}

	return MCPToolPrefix + name, nil
}

// flatBlock is the part of a content block the text helpers read, whether it arrived as decoded JSON or as a ccsession
// block.
type flatBlock struct{ Type, Text, Data, MimeType string }

func str(v any) string {
	s, _ := v.(string)

	return s
}

//nolint:cyclop // port of the reference; its control flow stays comparable
func flatBlocks(content any) ([]flatBlock, bool) {
	var out []flatBlock

	fromMap := func(m map[string]any) {
		typ := "undefined"
		if s, ok := m[fieldType].(string); ok {
			typ = s
		}

		out = append(out, flatBlock{typ, str(m[blockText]), str(m["data"]), str(m["mimeType"])})
	}

	switch c := content.(type) {
	case []any:
		out = []flatBlock{}

		for _, b := range c {
			if m, ok := b.(map[string]any); ok {
				fromMap(m)
			}
		}
	case []map[string]any:
		out = []flatBlock{}

		for _, m := range c {
			fromMap(m)
		}
	case []ccsession.Block:
		// Only converted user messages arrive as ccsession blocks (PlaceCarriedAttachments), and those hold text, image
		// and tool_result blocks.
		out = []flatBlock{}

		for _, b := range c {
			switch b := b.(type) {
			case ccsession.TextBlock:
				out = append(out, flatBlock{Type: blockText, Text: b.Text})
			case ccsession.ImageBlock:
				out = append(out, flatBlock{Type: blockImage, Data: b.Source.Data, MimeType: b.Source.MediaType})
			case ccsession.ToolResultBlock:
				out = append(out, flatBlock{Type: blockToolResult})
			default:
			}
		}
	default:
		return nil, false
	}

	return out, true
}

// MessageContentToText flattens a message's content to text.
func MessageContentToText(content any) string {
	if s, ok := content.(string); ok {
		return s
	}

	blocks, _ := flatBlocks(content)

	var parts []string

	hasText := false

	for _, b := range blocks {
		if b.Type == blockText && b.Text != "" {
			parts = append(parts, b.Text)
			hasText = true
		} else if b.Type != blockText && b.Type != blockImage {
			parts = append(parts, "["+b.Type+"]")
		}
	}

	if !hasText {
		return ""
	}

	return strings.Join(parts, "\n")
}

func base64Image(mimeType, data string) ccsession.ImageBlock {
	return ccsession.ImageBlock{
		Type: blockImage, Source: ccsession.ImageSource{Type: "base64", MediaType: mimeType, Data: data},
	}
}

// toolResultContent flattens a tool result to text, which is how Claude Code stores most of them.
func toolResultContent(content any) any { //nolint:cyclop // port of the reference
	blocks, isArray := flatBlocks(content)

	hasImage := false
	for _, b := range blocks {
		hasImage = hasImage || (b.Type == blockImage && b.Data != "" && b.MimeType != "")
	}

	if !isArray || !hasImage {
		return MessageContentToText(content)
	}

	out := []ccsession.Block{}

	for _, b := range blocks {
		switch {
		case b.Type == blockText && b.Text != "":
			out = append(out, ccsession.TextBlock{Type: blockText, Text: b.Text})
		case b.Type == blockImage && b.Data != "" && b.MimeType != "":
			out = append(out, base64Image(b.MimeType, b.Data))
		case b.Type != blockText && b.Type != blockImage:
			// Same marker MessageContentToText leaves, so the text and image paths
			// describe an extension's output the same way.
			out = append(out, ccsession.TextBlock{Type: blockText, Text: "[" + b.Type + "]"})
		default:
		}
	}

	return out
}

// nonEmptyToolResultContent is the result's content, or the placeholder Claude Code itself substitutes live for an
// empty one (the API rejects an empty result marked is_error).
func nonEmptyToolResultContent(msg map[string]any, custom map[string]string) (any, error) {
	content := toolResultContent(msg["content"])
	if text, ok := content.(string); !ok || strings.TrimSpace(text) != "" {
		return content, nil
	}

	if isError, _ := msg["isError"].(bool); isError {
		return "Command failed with no output", nil
	}

	name, err := MapPiToolNameToSdk(str(msg["toolName"]), custom)
	if err != nil {
		return nil, err
	}

	return "(" + name + " completed with no output)", nil
}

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

// MCPServerName is the in-process MCP server that carries PiG's tools to Claude Code; MCPToolPrefix starts the names
// Claude Code gives them.
const (
	MCPServerName = "custom-tools"
	MCPToolPrefix = "mcp__" + MCPServerName + "__"
)

//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var xmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;", "'", "&apos;")

// RenderSkillsBlock renders the skills Pi would put in its prompt.
func RenderSkillsBlock(skills []map[string]any, readTool string) (string, bool) {
	if readTool == "none" || len(skills) == 0 {
		return "", false
	}

	block := strings.TrimSpace(formatSkillsForPrompt(skills))
	if block == "" {
		return "", false
	}

	if readTool == "mcp" {
		return RewriteSkillsBlock(block), true
	}

	return block, true
}

// RewriteSkillsBlock names the MCP read tool in a rendered skills block.
func RewriteSkillsBlock(block string) string {
	return strings.Replace(block,
		"Use the read tool to load a skill's file",
		"Use the read tool ("+MCPToolPrefix+"read) to load a skill's file", 1)
}

// formatSkillsForPrompt is pi-coding-agent's formatSkillsForPrompt with the default "read" file reader
// (dist/core/skills.js).
func formatSkillsForPrompt(skills []map[string]any) string {
	var visible []map[string]any

	for _, s := range skills {
		if hidden, _ := s["disableModelInvocation"].(bool); !hidden {
			visible = append(visible, s)
		}
	}

	if len(visible) == 0 {
		return ""
	}

	lines := []string{
		"\n\nThe following skills provide specialized instructions for specific tasks.",
		"Use the read tool to load a skill's file when the task matches its description.",
		"When a skill file references a relative path, resolve it against the skill directory (parent of SKILL.md / " +
			"dirname of the path) and use that absolute path in tool commands.",
		"",
		"<available_skills>",
	}
	for _, s := range visible {
		lines = append(lines,
			"  <skill>",
			"    <name>"+xmlEscaper.Replace(str(s["name"]))+"</name>",
			"    <description>"+xmlEscaper.Replace(str(s["description"]))+"</description>",
			"    <location>"+xmlEscaper.Replace(str(s["filePath"]))+"</location>",
			"  </skill>")
	}

	return strings.Join(append(lines, "</available_skills>"), "\n")
}

// McpContent is the content array of an MCP tool result: text and image blocks.
type McpContent = []map[string]any

// McpResult is one PiG tool result for the MCP server to return to Claude Code.
type McpResult struct {
	Content    McpContent
	IsError    bool
	ToolCallID string
}

// ToolResultToMcpContent converts a pi toolResult message's content to MCP content, never returning an empty array.
func ToolResultToMcpContent(msg map[string]any) McpContent {
	empty := McpContent{{fieldType: blockText, blockText: ""}}

	content := msg["content"]
	if s, ok := content.(string); ok {
		return McpContent{{fieldType: blockText, blockText: s}}
	}

	flat, isArray := flatBlocks(content)
	if !isArray {
		return empty
	}

	blocks := McpContent{}

	for _, b := range flat {
		if b.Type == blockText && b.Text != "" {
			blocks = append(blocks, map[string]any{fieldType: blockText, blockText: b.Text})
		} else if b.Type == blockImage && b.Data != "" && b.MimeType != "" {
			blocks = append(blocks, map[string]any{fieldType: blockImage, "data": b.Data, "mimeType": b.MimeType})
		}
	}

	if len(blocks) == 0 {
		return empty
	}

	return blocks
}

// ExtractAllToolResults collects this turn's tool results from the context tail, walking back to the nearest assistant
// message (the turn boundary) and past user messages a steer or follow-up injected mid-execution.
func ExtractAllToolResults(messages []map[string]any) (results []McpResult, stopIdx int) {
	stopIdx = -1
	for i := len(messages) - 1; i >= 0 && stopIdx < 0; i-- {
		switch messages[i]["role"] {
		case "toolResult":
			isError, _ := messages[i]["isError"].(bool)
			results = append(
				results,
				McpResult{
					Content: ToolResultToMcpContent(messages[i]), IsError: isError, ToolCallID: str(messages[i]["toolCallId"]),
				},
			)
		case roleAssistant:
			stopIdx = i
		default:
		}
	}

	for i, j := 0, len(results)-1; i < j; i, j = i+1, j-1 {
		results[i], results[j] = results[j], results[i]
	}

	return results, stopIdx
}

// sectionRank is pi's canonical built-in section order.
var sectionRank = map[string]int{ //nolint:gochecknoglobals // read-only table
	"preamble": rankPreamble, "tools": rankTools, "rules": rankRules, "docs": rankDocs, "addendum": rankAddendum,
	"project_context": rankProjectContext, "skills": rankSkills, "cwd": rankCwd,
}

// The built-in sections in pi's order.
const (
	rankPreamble = iota
	rankTools
	rankRules
	rankDocs
	rankAddendum
	rankProjectContext
	rankSkills
	rankCwd
)

const customSectionRank = 8

// orderedMap is a JavaScript Map: re-setting a key keeps its position.
type orderedMap[V any] struct {
	keys   []string
	values map[string]V
}

func newOrderedMap[V any]() *orderedMap[V] { return &orderedMap[V]{values: map[string]V{}} }

func (m *orderedMap[V]) set(key string, v V) {
	if _, ok := m.values[key]; !ok {
		m.keys = append(m.keys, key)
	}

	m.values[key] = v
}

func (m *orderedMap[V]) delete(key string) {
	if _, ok := m.values[key]; !ok {
		return
	}

	delete(m.values, key)

	for i, k := range m.keys {
		if k == key {
			m.keys = append(m.keys[:i], m.keys[i+1:]...)

			return
		}
	}
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	return keys
}

// contentText joins the text blocks of a system message's content.
func contentText(content any) string {
	if s, ok := content.(string); ok {
		return s
	}

	blocks, _ := flatBlocks(content)

	var parts []string

	for _, b := range blocks {
		if b.Type == blockText {
			parts = append(parts, b.Text)
		}
	}

	return strings.Join(parts, "\n")
}

func messageList(messages any) []map[string]any {
	var out []map[string]any

	switch ms := messages.(type) {
	case []map[string]any:
		return ms
	case []any:
		for _, m := range ms {
			if mm, ok := m.(map[string]any); ok {
				out = append(out, mm)
			}
		}
	default:
	}

	return out
}

func toolName(tool any) string {
	m, _ := tool.(map[string]any)

	return str(m["name"])
}

// currentTools resolves the tool set after applying every system-message delta in order.
func currentTools(messages []map[string]any) []any {
	tools := newOrderedMap[any]()

	for _, m := range messages {
		if m["role"] != roleSystem {
			continue
		}

		removed, _ := m["toolsRemoved"].([]any)
		for _, t := range removed {
			tools.delete(toolName(t))
		}

		added, _ := m["toolsAdded"].([]any)
		for _, t := range added {
			tools.set(toolName(t), t)
		}
	}

	out := make([]any, len(tools.keys))
	for i, k := range tools.keys {
		out[i] = tools.values[k]
	}

	return out
}

// canonicalSystemPrompt replays the system messages and renders them in pi's section order, or reports false when there
// is nothing to render.
func canonicalSystemPrompt(messages []map[string]any, toolCount int) (string, bool) { //nolint:cyclop,gocognit
	var content []string

	sections := newOrderedMap[string]()
	seenTimestamp := false

	for _, m := range messages {
		if m["role"] != roleSystem {
			continue
		}

		seenTimestamp = seenTimestamp || m["timestamp"] != nil
		if text := contentText(m["content"]); text != "" {
			content = append(content, text)
		}

		patch, _ := m["sections"].(map[string]any)
		for _, name := range sortedKeys(patch) {
			if patch[name] == nil {
				sections.delete(name)
			} else if s, ok := patch[name].(string); ok {
				sections.set(name, s)
			}
		}
	}

	if !seenTimestamp && toolCount == 0 {
		return "", false
	}

	names := append([]string(nil), sections.keys...)
	rank := func(name string) int {
		if r, ok := sectionRank[name]; ok {
			return r
		}

		return customSectionRank
	}

	slices.SortStableFunc(names, func(a, b string) int { return cmp.Compare(rank(a), rank(b)) })

	var parts []string
	if text := strings.Join(content, "\n\n"); text != "" {
		parts = append(parts, text)
	}

	for _, n := range names {
		if s := sections.values[n]; s != "" {
			parts = append(parts, s)
		}
	}

	if len(parts) == 0 {
		return "", false
	}

	return strings.Join(parts, "\n\n"), true
}

// ToBridgeContext restores the systemPrompt and tools fields downstream consumers expect from PiG's transcript-shaped
// context, where the tool set rides in the system messages, and removes those messages from the history, which then
// comes back as []map[string]any.
func ToBridgeContext(context map[string]any) map[string]any {
	messages := messageList(context["messages"])

	hasSystem := false
	for _, m := range messages {
		hasSystem = hasSystem || m["role"] == roleSystem
	}

	if !hasSystem {
		return context
	}

	out := make(map[string]any, len(context)+addedSections)
	maps.Copy(out, context)

	delete(out, "systemPrompt")
	delete(out, "tools")

	tools := currentTools(messages)
	if prompt, ok := canonicalSystemPrompt(messages, len(tools)); ok {
		out["systemPrompt"] = prompt
	}

	if len(tools) > 0 {
		out["tools"] = tools
	}

	out["messages"] = NonSystemMessages(asAnySlice(messages))

	return out
}

func asAnySlice(messages []map[string]any) []any {
	out := make([]any, len(messages))
	for i, m := range messages {
		out[i] = m
	}

	return out
}

// NonSystemMessages is messages with every prompt-state system message removed.
func NonSystemMessages(messages []any) []map[string]any {
	out := []map[string]any{}

	for _, m := range messages {
		if mm, ok := m.(map[string]any); ok && mm["role"] != roleSystem {
			out = append(out, mm)
		}
	}

	return out
}

// addedSections is the number of sections the replay adds to the decoded context.
const addedSections = 2
