package ccsession

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf16"
)

// Cut is a resolved boundary: the uuid to resume at and its index in the transcript.
type Cut struct {
	UUID  string
	Index int
}

// ResolveCut resolves the boundary at uuid on the primary parent chain, then extends it over the chain records that
// follow before the next input or output (an attachment, a system record), so the cut keeps what belongs to that
// boundary.
func ResolveCut(records []Record, uuid string) (Cut, error) { //nolint:cyclop,funlen,gocognit // port of the reference
	index, err := boundaryIndex(records, uuid)
	if err != nil {
		return Cut{}, err
	}

	byUUID := map[string]Record{}

	for _, r := range records {
		if r.chainEntry() {
			byUUID[r.UUID] = r
		}
	}

	path := map[string]bool{}

	var leaf *Record

	for i := len(records) - 1; i >= 0; i-- {
		if records[i].chainEntry() {
			leaf = &records[i]

			break
		}
	}

	for leaf != nil && leaf.UUID != "" {
		if path[leaf.UUID] {
			//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
			return Cut{}, fmt.Errorf("cycle in session parent chain at %s", leaf.UUID)
		}

		path[leaf.UUID] = true
		if leaf.parentNull || leaf.ParentUUID == "" {
			break
		}

		parent, ok := byUUID[leaf.ParentUUID]
		if !ok {
			break
		}

		leaf = &parent
	}

	resolved := records[index].UUID
	if !path[resolved] {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return Cut{}, fmt.Errorf("cut boundary %s is not on the primary parent chain", resolved)
	}

	end := index
	for i := index + 1; i < len(records); i++ {
		r := records[i]
		if r.Type == roleUser || r.Type == roleAssistant || r.AttachmentType == "queued_command" {
			break
		}

		if r.chainEntry() && path[r.UUID] && r.ParentUUID == resolved {
			resolved, end = r.UUID, i
		}
	}

	return Cut{UUID: resolved, Index: end}, nil
}

// ToolResultBlocks indexes every tool_result block in the transcript's user messages by tool_use_id, verbatim.
func ToolResultBlocks(records []Record) map[string]json.RawMessage {
	byID := map[string]json.RawMessage{}

	for _, r := range records {
		if r.Type != roleUser {
			continue
		}

		for _, block := range r.Content {
			var head struct {
				Type string `json:"type"`
				ID   string `json:"tool_use_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
			}
			if json.Unmarshal(block, &head) == nil && head.Type == blockToolResult {
				byID[head.ID] = block
			}
		}
	}

	return byID
}

// SavePrefixSession writes prefix (retained records of another session, restamped with this session's id) followed by
// this session's records, the first of which is linked to parentUUID.
func SavePrefixSession(s *Session, prefix []Record, parentUUID string) (int, error) {
	var out [][]byte

	for _, r := range prefix {
		line, err := withField(r.Raw, "sessionId", s.sessionID)
		if err != nil {
			return 0, fmt.Errorf("ccsession: save prefix: %w", err)
		}

		out = append(out, line)
	}

	for i, raw := range s.Records() {
		line := []byte(raw)

		if i == 0 {
			var err error

			line, err = withField(line, "parentUuid", parentUUID)
			if err != nil {
				return 0, fmt.Errorf("ccsession: save prefix: %w", err)
			}
		}

		out = append(out, line)
	}

	//nolint:gosec // G301: Claude Code reads these directories as the user, so the CLI's own mode stays
	err := os.MkdirAll(filepath.Dir(s.path), 0o755)
	if err != nil {
		return 0, fmt.Errorf("ccsession: save prefix: %w", err)
	}

	//nolint:gosec // G302: the CLI's own file mode stays, so Claude Code can read it
	f, err := os.OpenFile(s.path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		return 0, fmt.Errorf("ccsession: save prefix: %w", err)
	}

	for _, line := range out {
		_, err := f.Write(append(line, '\n'))
		if err != nil {
			_ = f.Close()

			return 0, fmt.Errorf("ccsession: save prefix: %w", err)
		}
	}

	err = f.Close()
	if err != nil {
		return 0, fmt.Errorf("ccsession: save prefix: %w", err)
	}

	s.fileExists = true
	s.records = append(s.records, s.pending...)
	s.pending = nil

	return len(out), nil
}

// withField sets one top-level string field of a compact JSON object, keeping the object's key order: an existing key
// is rewritten in place, a missing one is appended.
func withField(line []byte, key, value string) ([]byte, error) {
	var fields map[string]json.RawMessage

	err := json.Unmarshal(line, &fields)
	if err != nil {
		return nil, err
	}

	//nolint:errchkjson // plain values, so encoding cannot fail
	encoded, _ := json.Marshal(value)

	//nolint:errchkjson // plain values, so encoding cannot fail
	quoted, _ := json.Marshal(key)
	if old, ok := fields[key]; ok {
		needle := append(append(append([]byte{}, quoted...), ':'), bytes.TrimSpace(old)...)
		if before, after, ok := bytes.Cut(line, needle); ok {
			return append(append(append([]byte{}, before...), append(append(quoted, ':'), encoded...)...), after...), nil
		}
	}

	trimmed := bytes.TrimRight(line, " \t\r\n")
	if !bytes.HasSuffix(trimmed, []byte("}")) {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return nil, errors.New("record is not a JSON object")
	}

	body := bytes.TrimSuffix(trimmed, []byte("}"))

	sep := ","
	if strings.TrimSpace(string(bytes.TrimPrefix(body, []byte("{")))) == "" {
		sep = ""
	}

	return append(append(append(body, []byte(sep)...), append(append(quoted, ':'), encoded...)...), '}'), nil
}

// VerifyWrittenSession checks that a saved session file round-trips and
// returns warnings (none when healthy); callers decide how to surface them.
func VerifyWrittenSession(jsonlPath, expectedSessionID string, expectedRecordCount int) []string {
	st, err := os.Stat(jsonlPath)
	if err != nil {
		return []string{fmt.Sprintf("file missing after save — path=%s err=%v", jsonlPath, err)}
	}

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	data, err := os.ReadFile(jsonlPath)
	if err != nil {
		return []string{fmt.Sprintf("file unreadable — path=%s size=%d err=%v", jsonlPath, st.Size(), err)}
	}

	content := string(data)

	var lines []string

	for l := range strings.SplitSeq(content, "\n") {
		if strings.TrimSpace(l) != "" {
			lines = append(lines, l)
		}
	}

	if len(lines) != expectedRecordCount {
		return []string{fmt.Sprintf("record count mismatch — expected=%d actual=%d path=%s bytes=%d",
			expectedRecordCount, len(lines), jsonlPath, len(utf16.Encode([]rune(content))))}
	}

	if len(lines) == 0 { // the library parses lines[0] regardless and reports it as malformed
		return []string{fmt.Sprintf("malformed JSONL — path=%s err=no records", jsonlPath)}
	}

	first, err := recordSessionID(lines[0])

	var last any
	if err == nil {
		last, err = recordSessionID(lines[len(lines)-1])
	}

	if err != nil {
		return []string{fmt.Sprintf("malformed JSONL — path=%s err=%v", jsonlPath, err)}
	}

	if first != expectedSessionID || last != expectedSessionID {
		return []string{fmt.Sprintf("sessionId drift — expected=%s first=%v last=%v", expectedSessionID, first, last)}
	}

	return nil
}
