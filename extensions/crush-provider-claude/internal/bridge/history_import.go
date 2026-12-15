package bridge

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/ccsession"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/convert"
	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/digest"
)

// importWrite is one record ImportHistory wrote: its uuid, the pi messages it came from, and how many tool calls were
// still open after it.
type importWrite struct {
	uuid    string
	sources []int
	pending int
}

// historyImport is the state of one ImportHistory run.
type historyImport struct {
	session   *ccsession.Session
	messages  []map[string]any
	sanitized map[string]string
	writes    []importWrite
	direct    map[int]bool
	pending   map[string]struct{}
}

// ImportHistory writes messages into session and returns their recording. The repaired messages are emitted here rather
// than through ImportMessages, so each write's uuid is known and a mixed user message's two records are both tracked.
func ImportHistory(
	session *ccsession.Session,
	messages []map[string]any,
	custom map[string]string,
	carried []convert.CarriedAttachment,
	results map[string]json.RawMessage,
) (Recording, error) {
	anthropic, sanitized, origins, err := convert.PiMessages(messages, custom, results)
	if err != nil {
		return Recording{}, fmt.Errorf("convert pi messages: %w", err)
	}

	repaired, origin := ccsession.RepairWithOrigin(anthropic)
	placed, _ := convert.PlaceCarriedAttachments(carried, repaired)

	imp := &historyImport{
		session: session, messages: messages, sanitized: sanitized,
		direct: map[int]bool{}, pending: map[string]struct{}{},
	}

	var previousSources []int

	for i, message := range repaired {
		sources := previousSources
		if origin[i] >= 0 {
			sources = imp.sourcesOf(message, origins[origin[i]])
		}

		err = imp.write(message, sources)
		if err != nil {
			return Recording{}, err
		}

		err = imp.placeAttachments(placed, i, sources)
		if err != nil {
			return Recording{}, err
		}

		previousSources = sources
	}

	digests, err := digest.Messages(messages)
	if err != nil {
		return Recording{}, fmt.Errorf("digest pi messages: %w", err)
	}

	recorded := imp.recording(digests)

	err = recorded.Validate()
	if err != nil {
		return Recording{}, err
	}

	return recorded, nil
}

// placeAttachments writes the carried attachments that follow repaired message i.
func (h *historyImport) placeAttachments(placed []ccsession.ImportAttachment, i int, sources []int) error {
	for _, a := range placed {
		if a.AfterIndex != i {
			continue
		}

		err := h.session.AddAttachment(a.Attachment)
		if err != nil {
			return fmt.Errorf("import attachment: %w", err)
		}

		h.emit(sources)
	}

	return nil
}

// emit notes that the record just written came from sources.
func (h *historyImport) emit(sources []int) {
	h.writes = append(h.writes, importWrite{h.session.LastUUID(), sources, len(h.pending)})
}

// sourcesOf returns the pi messages a repaired message was made from, and marks them as written directly. A tool-result
// message counts only when it carries the block of its own call.
func (h *historyImport) sourcesOf(message ccsession.Message, candidates []int) []int {
	var sources []int

	for _, index := range candidates {
		pi := h.messages[index]
		if pi["role"] != kindToolResult || h.carriesResult(message, h.sanitized[str(pi["toolCallId"])]) {
			sources = append(sources, index)
		}
	}

	for _, index := range sources {
		h.direct[index] = true
	}

	return sources
}

// carriesResult reports whether message holds the tool result block for id.
func (h *historyImport) carriesResult(message ccsession.Message, id string) bool {
	for _, b := range typed[[]ccsession.Block](message.Content) {
		if blockID, ok := toolResultBlockID(b); ok && blockID == id {
			return true
		}
	}

	return false
}

// write adds one repaired message to the session as the records it needs.
func (h *historyImport) write(message ccsession.Message, sources []int) error {
	if message.Role == kindAssistant {
		blocks := assistantBlocks(message.Content)
		for _, b := range blocks {
			if tu, ok := b.(ccsession.ToolUseBlock); ok {
				h.pending[tu.ID] = struct{}{}
			}
		}

		err := h.session.AddAssistantMessage(blocks, "")
		if err != nil {
			return fmt.Errorf("import assistant message: %w", err)
		}

		h.emit(sources)

		return nil
	}

	if text, ok := message.Content.(string); ok {
		err := h.session.AddUserMessage(text)
		if err != nil {
			return fmt.Errorf("import user message: %w", err)
		}

		h.emit(sources)

		return nil
	}

	return h.writeUserBlocks(typed[[]ccsession.Block](message.Content), sources)
}

// assistantBlocks is an assistant message's content as blocks; a plain string becomes one text block.
func assistantBlocks(content any) []ccsession.Block {
	if text, ok := content.(string); ok {
		return []ccsession.Block{ccsession.TextBlock{Type: kindText, Text: text}}
	}

	return typed[[]ccsession.Block](content)
}

// writeUserBlocks writes a user message's tool results as one record and the rest as another.
func (h *historyImport) writeUserBlocks(blocks []ccsession.Block, sources []int) error {
	var toolResults, rest []ccsession.Block

	for _, b := range blocks {
		if id, ok := toolResultBlockID(b); ok {
			delete(h.pending, id)

			toolResults = append(toolResults, b)
		} else {
			rest = append(rest, b)
		}
	}

	if len(toolResults) > 0 {
		// Verbatim, so a block copied from CC keeps CC's key order.
		err := h.session.AddToolResultBlocks(toolResults)
		if err != nil {
			return fmt.Errorf("import tool results: %w", err)
		}

		h.emit(sources)
	}

	if len(rest) > 0 {
		err := h.session.AddUserMessage(rest)
		if err != nil {
			return fmt.Errorf("import user message: %w", err)
		}

		h.emit(sources)
	}

	return nil
}

// recording names, for each pi message, the record that covers it and whether a cut may follow it.
func (h *historyImport) recording(digests []string) Recording {
	recorded := Recording{Digests: digests, UUIDs: []string{}, Cuttable: []bool{}}
	boundary := -1
	// Repair closes CC's batches with synthetic results, but only a real pi
	// result closes the logical prefix: a later suffix must retain its call.
	piPending := map[string]struct{}{}

	for i := range h.messages {
		updatePendingTools(piPending, h.messages[i])

		for j, w := range h.writes {
			if slices.Contains(w.sources, i) && j > boundary {
				boundary = j
			}
		}

		uuid, cuttable := "", false
		if h.direct[i] && boundary >= 0 {
			uuid = h.writes[boundary].uuid
			cuttable = len(piPending) == 0 && h.writes[boundary].pending == 0 && !h.writesLaterSources(boundary, i)
		}

		recorded.UUIDs = append(recorded.UUIDs, uuid)
		recorded.Cuttable = append(recorded.Cuttable, cuttable)
	}

	return recorded
}

// writesLaterSources reports whether a write up to boundary came from a pi message after index.
func (h *historyImport) writesLaterSources(boundary, index int) bool {
	for _, w := range h.writes[:boundary+1] {
		if slices.ContainsFunc(w.sources, func(source int) bool { return source > index }) {
			return true
		}
	}

	return false
}

func updatePendingTools(pending map[string]struct{}, message map[string]any) {
	switch message["role"] {
	case kindAssistant:
		content := list(message[keyContent])
		if len(content) == 0 {
			return
		}

		for k := range pending {
			delete(pending, k)
		}

		for _, raw := range content {
			if block := obj(raw); block[keyType] == kindToolCall {
				pending[str(block["id"])] = struct{}{}
			}
		}
	case kindToolResult:
		delete(pending, str(message["toolCallId"]))
	default:
		// Other roles open and close no tool call.
	}
}

func toolResultBlockID(b ccsession.Block) (string, bool) {
	switch tr := b.(type) {
	case ccsession.ToolResultBlock:
		return tr.ToolUseID, true
	case ccsession.RawBlock:
		var head struct {
			ID string `json:"tool_use_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
		}

		_ = json.Unmarshal(tr, &head) // malformed input keeps the zero value

		return head.ID, true
	}

	return "", false
}
