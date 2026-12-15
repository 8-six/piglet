package ccsession

import (
	"bytes"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"
)

const (
	defaultVersion   = "2.1.83"
	defaultGitBranch = "HEAD"
	defaultModel     = "claude-sonnet-4-6"
	timestampLayout  = "2006-01-02T15:04:05.000Z"
)

//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var adjectives = []string{
	"ancient", "bold", "bright", "calm", "clever", "cool", "crimson", "daring", "eager", "fast", "fierce",
	"gentle", "golden", "happy", "hidden", "iron", "keen", "lively", "mighty", "nimble", "pale", "proud",
	"quick", "rapid", "sharp", "silent", "smooth", "steady", "swift", "vivid", "warm", "wild",
}

//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var nouns = []string{
	"arrow", "badge", "beacon", "blade", "brook", "castle", "cedar", "cloud", "comet", "crest", "dawn",
	"drift", "eagle", "ember", "falcon", "flame", "forge", "gale", "grove", "harbor", "hawk", "jade",
	"kettle", "lance", "maple", "marsh", "needle", "oak", "pearl", "pine", "ridge", "river", "rune",
	"sage", "shade", "spark", "stone", "thorn", "tower", "wave",
}

// Options configures Create. Empty fields take the library's defaults.
type Options struct {
	ProjectPath, ClaudeDir, Cwd, GitBranch, Version, Model, SessionID string
}

// Session is one Claude Code session file. It holds unguarded mutable state and must be used from a single goroutine.
type Session struct {
	sessionID     string
	path          string
	records       []RawRecord
	pending       []RawRecord
	lastUUID      *string
	slug          string
	cwd           string
	version       string
	gitBranch     string
	model         string
	fileExists    bool
	nextTimestamp time.Time
}

// ID returns the session id.
func (s *Session) ID() string { return s.sessionID }

// Path returns the JSONL file path.
func (s *Session) Path() string { return s.path }

// LastUUID is the uuid of the record last added, "" when there is none.
func (s *Session) LastUUID() string {
	if s.lastUUID == nil {
		return ""
	}

	return *s.lastUUID
}

// Records returns saved records followed by pending ones.
func (s *Session) Records() []json.RawMessage {
	out := make([]json.RawMessage, 0, len(s.records)+len(s.pending))
	out = append(out, s.records...)

	return append(out, s.pending...)
}

// Create starts an empty session; nothing touches disk until Save.
func Create(o Options) (*Session, error) {
	if o.ProjectPath == "" {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return nil, errors.New("ccsession: create: project path is empty")
	}

	id := o.SessionID
	if id == "" {
		var err error

		id, err = randomUUID()
		if err != nil {
			return nil, fmt.Errorf("ccsession: create: %w", err)
		}
	}

	projectPath := NormalizeProjectPath(o.ProjectPath)

	cwd := projectPath
	if o.Cwd != "" {
		cwd = NormalizeProjectPath(o.Cwd)
	}

	slug, err := generateSlug()
	if err != nil {
		return nil, fmt.Errorf("ccsession: create: %w", err)
	}

	return &Session{
		sessionID:     id,
		path:          SessionPath(o.ClaudeDir, projectPath, id),
		slug:          slug,
		cwd:           cwd,
		version:       orDefault(o.Version, defaultVersion),
		gitBranch:     orDefault(o.GitBranch, defaultGitBranch),
		model:         orDefault(o.Model, defaultModel),
		nextTimestamp: time.Now().UTC().Truncate(time.Millisecond),
	}, nil
}

// recordHead is the part of a record the chain check reads.
type recordHead struct {
	UUID       string  `json:"uuid"`
	ParentUUID *string `json:"parentUuid"`
	SessionID  string  `json:"sessionId"`
}

// Open reads an existing session file. Records are kept verbatim; session settings come from the first user or
// assistant record, as in the library.
//
//nolint:funlen // port of the reference; its control flow stays comparable
func Open(sessionID, projectPath, claudeDir string) (*Session, error) {
	path := SessionPath(claudeDir, projectPath, sessionID)

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("ccsession: open: %w", err)
	}

	s := &Session{
		sessionID:     sessionID,
		path:          path,
		cwd:           NormalizeProjectPath(projectPath),
		version:       defaultVersion,
		gitBranch:     defaultGitBranch,
		model:         defaultModel,
		fileExists:    true,
		nextTimestamp: time.Now().UTC().Truncate(time.Millisecond),
	}

	s.slug, err = generateSlug()
	if err != nil {
		return nil, fmt.Errorf("ccsession: open: %w", err)
	}

	seenFirst := false

	for i, line := range strings.Split(string(data), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		// Untyped, so a foreign record whose fields have other types is kept, as the library keeps it.
		var rec any

		err := json.Unmarshal([]byte(line), &rec)
		if err != nil {
			return nil, fmt.Errorf("ccsession: open: %s line %d: %w", path, i+1, err)
		}

		fields, _ := rec.(map[string]any)
		field := func(k string) string {
			v, _ := fields[k].(string)

			return v
		}

		s.records = append(s.records, RawRecord(line))

		typ := field("type")
		if !seenFirst && (typ == roleUser || typ == roleAssistant) {
			seenFirst = true
			s.sessionID = orDefault(field("sessionId"), s.sessionID)
			s.slug = orDefault(field("slug"), s.slug)
			s.cwd = orDefault(field("cwd"), s.cwd)
			s.version = orDefault(field("version"), s.version)
			s.gitBranch = orDefault(field("gitBranch"), s.gitBranch)
		}

		if typ == roleUser || typ == roleAssistant || typ == typeAttachment {
			uuid := field("uuid")
			s.lastUUID = &uuid
		}
	}

	return s, nil
}

// Delete removes the session file and its companion directory.
func Delete(sessionID, projectPath, claudeDir string) error {
	if sessionID == "" || strings.ContainsAny(sessionID, `/\`) {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return fmt.Errorf("ccsession: delete: invalid session id %q", sessionID)
	}

	path := SessionPath(claudeDir, projectPath, sessionID)

	err := os.Remove(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return fmt.Errorf("ccsession: delete: %w", err)
	}

	err = os.RemoveAll(strings.TrimSuffix(path, ".jsonl"))
	if err != nil {
		return fmt.Errorf("ccsession: delete: %w", err)
	}

	return nil
}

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

// AddAssistantMessage adds an assistant message. An empty stopReason becomes "tool_use" when the content holds a
// tool_use block, else "end_turn".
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

// AddToolResults adds a user message holding the tool results.
func (s *Session) AddToolResults(results []ToolResultBlock) error {
	if len(results) == 0 {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return errors.New("ccsession: AddToolResults: results are empty; Anthropic rejects empty message content")
	}

	blocks := make([]Block, len(results))
	for i, r := range results {
		r.Type = blockToolResult
		blocks[i] = r
	}

	return s.AddToolResultBlocks(blocks)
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

// AddToolCalls adds one assistant message of tool_use blocks (stop reason "tool_use"), assigning a toolu_syn_ id to any
// call without one.
func (s *Session) AddToolCalls(calls []ToolUseBlock) error {
	blocks := make([]Block, len(calls))
	for i, c := range calls {
		c.Type = blockToolUse
		if c.ID == "" {
			id, err := randomHex("toolu_syn_", syntheticToolIDBytes)
			if err != nil {
				return err
			}

			c.ID = id
		}

		blocks[i] = c
	}

	return s.AddAssistantMessage(blocks, blockToolUse)
}

// AddAttachment adds an attachment record, a link in the uuid chain.
func (s *Session) AddAttachment(att map[string]any) error {
	return s.appendRecord(func(base Base) any {
		return AttachmentRecord{Type: typeAttachment, Attachment: att, Base: base}
	})
}

// appendRecord builds a record on the next base fields and stores it through appendRaw. A failed append leaves the
// session unchanged.
//
//nolint:funcorder // the helper stays next to its caller, as in the reference
func (s *Session) appendRecord(build func(Base) any) error {
	uuid, err := randomUUID()
	if err != nil {
		return err
	}

	base := Base{
		UUID:       uuid,
		ParentUUID: s.lastUUID,
		SessionID:  s.sessionID,
		Timestamp:  s.nextTimestamp.Format(timestampLayout),
		Cwd:        s.cwd,
		UserType:   "external",
		Version:    s.version,
		GitBranch:  s.gitBranch,
		Slug:       s.slug,
		Entrypoint: "cli",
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
//
//nolint:funcorder // the helper stays next to its caller, as in the reference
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

func sameUUID(a, b *string) bool {
	if a == nil || b == nil {
		return a == b
	}

	return *a == *b
}

func describeUUID(u *string) string {
	if u == nil {
		return "null"
	}

	return *u
}

func orDefault(v, def string) string {
	if v == "" {
		return def
	}

	return v
}

func randomHex(prefix string, nBytes int) (string, error) {
	b := make([]byte, nBytes)

	_, err := rand.Read(b)
	if err != nil {
		return "", fmt.Errorf("ccsession: random id: %w", err)
	}

	return prefix + hex.EncodeToString(b), nil
}

func randomUUID() (string, error) {
	var b [16]byte

	_, err := rand.Read(b[:])
	if err != nil {
		return "", fmt.Errorf("ccsession: random uuid: %w", err)
	}

	b[6] = b[6]&uuidKeepLow4 | uuidVersion4Bits
	b[8] = b[8]&uuidKeepLow6 | uuidVariantBits
	h := hex.EncodeToString(b[:])

	return h[0:8] + "-" + h[8:12] + "-" + h[12:16] + "-" + h[16:20] + "-" + h[20:], nil
}

func generateSlug() (string, error) {
	pick := func(words []string) (string, error) {
		n, err := rand.Int(rand.Reader, big.NewInt(int64(len(words))))
		if err != nil {
			return "", fmt.Errorf("ccsession: slug: %w", err)
		}

		return words[n.Int64()], nil
	}

	a, err := pick(adjectives)
	if err != nil {
		return "", err
	}

	b, err := pick(adjectives)
	if err != nil {
		return "", err
	}

	n, err := pick(nouns)
	if err != nil {
		return "", err
	}

	return a + "-" + b + "-" + n, nil
}

// ImportMessages repairs msgs and adds them to the session, dispatching by role and content type as the library's
// importMessages does. Each attachment follows the record(s) of the message whose original index is AfterIndex;
// out-of-range attachments are skipped, as the library does.
func (s *Session) ImportMessages(msgs []Message, attachments []ImportAttachment) error {
	repaired, origin := RepairWithOrigin(msgs)
	following := map[int][]ImportAttachment{}

	for _, a := range attachments {
		// shortcut: the library's console.warn for a skipped attachment is dropped, since the extension may not write
		// stderr; return the skipped ones if a caller needs to log them.
		if a.AfterIndex >= 0 && a.AfterIndex < len(msgs) {
			following[a.AfterIndex] = append(following[a.AfterIndex], a)
		}
	}

	for i, msg := range repaired {
		err := s.importMessage(msg)
		if err != nil {
			return fmt.Errorf("ccsession: import message %d: %w", i, err)
		}

		if origin[i] < 0 {
			continue
		}

		for _, a := range following[origin[i]] {
			err := s.AddAttachment(a.Attachment)
			if err != nil {
				return fmt.Errorf("ccsession: import attachment after message %d: %w", origin[i], err)
			}
		}
	}

	return nil
}

func (s *Session) importMessage(msg Message) error {
	if msg.Role == roleAssistant {
		if text, ok := msg.Content.(string); ok {
			return s.AddAssistantMessage([]Block{TextBlock{Type: blockText, Text: text}}, "")
		}

		blocks, _ := msg.Content.([]Block)

		return s.AddAssistantMessage(blocks, "")
	}

	blocks, ok := msg.Content.([]Block)
	if !ok {
		return s.AddUserMessage(msg.Content)
	}

	var results, rest []Block

	for _, b := range blocks {
		if b.blockType() == blockToolResult {
			results = append(results, b)
		} else {
			rest = append(rest, b)
		}
	}

	if len(results) > 0 {
		err := s.AddToolResultBlocks(results)
		if err != nil {
			return err
		}
	}

	if len(rest) > 0 {
		return s.AddUserMessage(rest)
	}

	return nil
}

// Bits of an RFC 4122 version 4 UUID: the masks keep the free bits, the others set the version and the variant.
const (
	uuidKeepLow4     = 0x0f
	uuidKeepLow6     = 0x3f
	uuidVersion4Bits = 0x40
	uuidVariantBits  = 0x80
)

// Random bytes in the ids of synthesized records, as Claude Code writes them.
const (
	syntheticIDBytes     = 12
	syntheticToolIDBytes = 10
)
