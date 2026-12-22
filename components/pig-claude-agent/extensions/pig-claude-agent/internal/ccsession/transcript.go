package ccsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
)

// Port of pi-claude-bridge src/session-transcript.ts: reading a Claude Code transcript the bridge is about to keep a
// prefix of, resolving a cut on its primary parent chain, and writing a retained prefix ahead of a fresh suffix.

// Record is one transcript line with the fields the cut logic reads decoded.
type Record struct {
	Raw  RawRecord
	Type string
	UUID string
	// ParentUUID is the record's parent; HasParent is false when the key is absent (a chain entry has it as a string or
	// JSON null).
	ParentUUID string
	HasParent  bool
	parentNull bool
	// AttachmentType and SourceUUID are the attachment record's type and, for a queued_command, the uuid of the input
	// it replays.
	AttachmentType string
	SourceUUID     string
	// Content is message.content when it is an array, else nil.
	Content []json.RawMessage
}

// chainEntry reports whether r is a link in the uuid parent chain.
func (r Record) chainEntry() bool {
	switch r.Type {
	case roleUser, roleAssistant, typeAttachment, "system":
	default:
		return false
	}

	return r.UUID != "" && r.HasParent && (r.parentNull || r.ParentUUID != "")
}

// auditTypes are Claude Code's per-request log records, which it never reads back.
//
//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var auditTypes = map[string]bool{"api-request": true, "api-request-shape": true, "api-request-blob": true}

func decodeRecord(line []byte) (Record, error) {
	var head struct {
		Type       string          `json:"type"`
		UUID       string          `json:"uuid"`
		ParentUUID json.RawMessage `json:"parentUuid"`
		//nolint:revive // the shape follows the reference
		Attachment struct {
			Type       string `json:"type"`
			SourceUUID string `json:"source_uuid"` //nolint:tagliatelle // wire format of the Claude Code CLI
		} `json:"attachment"`
		//nolint:revive // the shape follows the reference
		Message struct {
			Content json.RawMessage `json:"content"`
		} `json:"message"`
	}

	err := json.Unmarshal(line, &head)
	if err != nil {
		return Record{}, err
	}

	r := Record{
		Raw: append(RawRecord(nil), line...), Type: head.Type, UUID: head.UUID,
		AttachmentType: head.Attachment.Type, SourceUUID: head.Attachment.SourceUUID,
	}
	if len(head.ParentUUID) > 0 {
		r.HasParent = true
		if bytes.Equal(head.ParentUUID, []byte("null")) {
			r.parentNull = true
		} else {
			_ = json.Unmarshal(head.ParentUUID, &r.ParentUUID) // malformed input keeps the zero value
		}
	}

	if len(head.Message.Content) > 0 && head.Message.Content[0] == '[' {
		_ = json.Unmarshal(head.Message.Content, &r.Content) // malformed input keeps the zero value
	}

	return r, nil
}

// ReadTranscript reads a session file.
func ReadTranscript(sessionID, projectPath, claudeDir string) ([]Record, error) {
	path := SessionPath(claudeDir, projectPath, sessionID)

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ccsession: read transcript: %w", err)
	}

	end := bytes.LastIndexByte(data, '\n') + 1

	var records []Record

	for i, line := range bytes.Split(data[:end], []byte("\n")) {
		if len(bytes.TrimSpace(line)) == 0 {
			continue
		}

		r, err := decodeRecord(line)
		if err != nil {
			return nil, fmt.Errorf("ccsession: read transcript: %s line %d: %w", path, i+1, err)
		}

		if !auditTypes[r.Type] {
			records = append(records, r)
		}
	}

	if tail := bytes.TrimSpace(data[end:]); len(tail) > 0 {
		r, err := decodeRecord(tail)
		if err == nil && !auditTypes[r.Type] {
			records = append(records, r)
		}
	}

	return records, nil
}

// FindBoundary is the index of the record with uuid, or of the queued_command attachment replaying the input with that
// uuid; -1 when absent.
func FindBoundary(records []Record, uuid string) int {
	for i, r := range records {
		if r.UUID == uuid || (r.Type == typeAttachment && r.AttachmentType == "queued_command" && r.SourceUUID == uuid) {
			return i
		}
	}

	return -1
}

func boundaryIndex(records []Record, uuid string) (int, error) {
	if uuid == "" {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return -1, errors.New("cannot resolve a null or empty session boundary")
	}

	i := FindBoundary(records, uuid)
	if i < 0 {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return -1, fmt.Errorf("session boundary %s is absent from the transcript", uuid)
	}

	return i, nil
}

// recordSessionID reads a record's sessionId as the TypeScript does: a null record is malformed (reading its property
// throws), any other non-object has none.
func recordSessionID(line string) (any, error) {
	var rec any

	err := json.Unmarshal([]byte(line), &rec)
	if err != nil {
		return nil, err
	}

	if rec == nil {
		//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
		return nil, errors.New("Cannot read properties of null (reading 'sessionId')")
	}

	fields, _ := rec.(map[string]any)

	return fields["sessionId"], nil
}
