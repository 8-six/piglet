package ccsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"time"
)

// AddUserMessage adds a user message; content is a string or a []Block.
func (s *Session) AddUserMessage(content any) error {
	if v := reflect.ValueOf(content); v.Kind() == reflect.Slice && v.Len() == 0 {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return errors.New("ccsession: AddUserMessage: content array is empty; Anthropic rejects empty message content")
	}

	return s.appendRecord(func(base Base) any {
		return UserRecord{Type: roleUser, Base: base, Message: Message{Role: roleUser, Content: content}}
	})
}

// AddAssistantMessage adds an assistant message.
func (s *Session) AddAssistantMessage(content []Block, stopReason string) error {
	if len(content) == 0 {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return errors.New("ccsession: AddAssistantMessage: content array is empty")
	}

	if stopReason == "" {
		stopReason = "end_turn"

		for _, b := range content {
			if b.blockType() == blockToolUse {
				stopReason = "tool_use"
			}
		}
	}

	msgID, err := randomHex("msg_syn_", syntheticIDBytes)
	if err != nil {
		return err
	}

	reqID, err := randomHex("req_syn_", syntheticIDBytes)
	if err != nil {
		return err
	}

	return s.appendRecord(func(base Base) any {
		return AssistantRecord{
			Type:      roleAssistant,
			Base:      base,
			RequestID: reqID,
			Message: AssistantMessage{
				ID: msgID, Type: "message", Role: roleAssistant, Model: s.model,
				Content: content, StopReason: stopReason,
			},
		}
	})
}

// AddToolResultBlocks adds a user message of tool_result blocks written exactly as given (cc-session-io 0.4.1
// addToolResultBlocks): a RawBlock keeps Claude Code's key order.
func (s *Session) AddToolResultBlocks(blocks []Block) error {
	if len(blocks) == 0 {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return errors.New("ccsession: AddToolResultBlocks: blocks are empty; Anthropic rejects empty message content")
	}

	for _, b := range blocks {
		if b.blockType() != blockToolResult {
			//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
			return fmt.Errorf("ccsession: AddToolResultBlocks: %s block is not a tool_result", b.blockType())
		}
	}

	return s.AddUserMessage(blocks)
}

// AddAttachment adds an attachment record, a link in the uuid chain.
func (s *Session) AddAttachment(att map[string]any) error {
	return s.appendRecord(func(base Base) any {
		return AttachmentRecord{Type: typeAttachment, Attachment: att, Base: base}
	})
}

// Save writes pending records: a new file on first save, an append afterwards.
func (s *Session) Save() error {
	if len(s.pending) == 0 {
		return nil
	}

	//nolint:gosec // G301: Claude Code reads these directories as the user, so the CLI's own mode stays
	err := os.MkdirAll(filepath.Dir(s.path), 0o755)
	if err != nil {
		return fmt.Errorf("ccsession: save: %w", err)
	}

	var data []byte
	for _, r := range s.pending {
		data = append(append(data, r...), '\n')
	}

	flags := os.O_WRONLY | os.O_CREATE | os.O_TRUNC
	if s.fileExists {
		flags = os.O_WRONLY | os.O_CREATE | os.O_APPEND
	}

	//nolint:gosec // G302: the CLI's own file mode stays, so Claude Code can read it
	f, err := os.OpenFile(s.path, flags, 0o644)
	if err != nil {
		return fmt.Errorf("ccsession: save: %w", err)
	}

	_, err = f.Write(data)
	if err != nil {
		_ = f.Close()

		return fmt.Errorf("ccsession: save: %w", err)
	}

	err = f.Close()
	if err != nil {
		return fmt.Errorf("ccsession: save: %w", err)
	}

	s.fileExists = true
	s.records = append(s.records, s.pending...)
	s.pending = nil

	return nil
}

// appendRecord builds a record on the next base fields and stores it through appendRaw.
func (s *Session) appendRecord(build func(Base) any) error {
	uuid, err := randomUUID()
	if err != nil {
		return err
	}

	base := Base{
		UUID: uuid, ParentUUID: s.lastUUID, SessionID: s.sessionID, Timestamp: s.nextTimestamp.Format(timestampLayout),
		Cwd: s.cwd, UserType: "external", Version: s.version, GitBranch: s.gitBranch, Slug: s.slug, Entrypoint: "cli",
	}

	raw, err := marshalRecord(build(base))
	if err != nil {
		return err
	}

	err = s.appendRaw(raw)
	if err != nil {
		return err
	}

	s.nextTimestamp = s.nextTimestamp.Add(time.Millisecond)

	return nil
}

// appendRaw is the single gate for pending records: the record's parentUuid must be the current chain tail and its
// sessionId this session's, because a dangling parent makes Claude Code resume with an empty context silently.
func (s *Session) appendRaw(raw RawRecord) error {
	var head recordHead

	err := json.Unmarshal(raw, &head)
	if err != nil {
		return fmt.Errorf("ccsession: append: %w", err)
	}

	if head.SessionID != s.sessionID {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return fmt.Errorf("ccsession: append: sessionId %q does not match session %q", head.SessionID, s.sessionID)
	}

	if !sameUUID(head.ParentUUID, s.lastUUID) {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return fmt.Errorf("ccsession: append: parentUuid %s is not the last record's uuid %s; "+
			"a broken chain makes Claude Code resume with empty context",
			describeUUID(head.ParentUUID), describeUUID(s.lastUUID))
	}

	s.pending = append(s.pending, raw)
	uuid := head.UUID
	s.lastUUID = &uuid

	return nil
}

// marshalRecord matches JSON.stringify: no HTML escaping, no trailing newline.
func marshalRecord(v any) (RawRecord, error) {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)

	err := enc.Encode(v)
	if err != nil {
		return nil, fmt.Errorf("ccsession: encode record: %w", err)
	}

	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}
