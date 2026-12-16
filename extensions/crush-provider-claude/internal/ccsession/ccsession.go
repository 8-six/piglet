// Package ccsession ports the subset of the Node library cc-session-io 0.4.0 that the bridge uses: Claude Code session
// file paths, records and chained writes.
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
	"os/user"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/text/unicode/norm"
)

const maxSanitizedLength = 200

// ClaudeDir returns override, else CLAUDE_CONFIG_DIR, else ~/.claude.
func ClaudeDir(override string) string {
	if override != "" {
		return override
	}

	if dir := os.Getenv("CLAUDE_CONFIG_DIR"); dir != "" {
		return dir
	}

	home, err := os.UserHomeDir()
	if err != nil {
		// HOME is unset: Node's os.homedir() then reads the passwd entry.
		u, uerr := user.Current()
		if uerr == nil {
			home = u.HomeDir
		}
	}

	return filepath.Join(home, ".claude")
}

// NormalizeProjectPath resolves symlinks then applies NFC; when the path cannot be resolved it applies NFC to the raw
// path.
func NormalizeProjectPath(p string) string {
	resolved, err := filepath.EvalSymlinks(p)
	if err == nil {
		abs, err := filepath.Abs(resolved)
		if err == nil {
			return norm.NFC.String(abs)
		}
	}

	return norm.NFC.String(p)
}

// ProjectPathToHash replaces every non-alphanumeric UTF-16 code unit with "-" (as the library's JS regex does) and,
// past 200 units, truncates and appends the base36 of the absolute 32-bit djb2 hash.
func ProjectPathToHash(p string) string {
	units := utf16.Encode([]rune(p))

	sanitized := make([]byte, len(units))
	for i, u := range units {
		if u < 128 && (u >= '0' && u <= '9' || u >= 'a' && u <= 'z' || u >= 'A' && u <= 'Z') {
			sanitized[i] = byte(u)
		} else {
			sanitized[i] = '-'
		}
	}

	if len(sanitized) <= maxSanitizedLength {
		return string(sanitized)
	}

	var h int32
	for _, u := range units {
		h = h<<5 - h + int32(u)
	}

	abs := int64(h)
	if abs < 0 {
		abs = -abs
	}

	return string(sanitized[:maxSanitizedLength]) + "-" + strconv.FormatInt(abs, 36)
}

// ProjectDir is <claudeDir>/projects/<hash of the normalised project path>.
func ProjectDir(claudeDir, projectPath string) string {
	return filepath.Join(ClaudeDir(claudeDir), "projects", ProjectPathToHash(NormalizeProjectPath(projectPath)))
}

// SessionPath is the session's JSONL file inside ProjectDir.
func SessionPath(claudeDir, projectPath, sessionID string) string {
	return filepath.Join(ProjectDir(claudeDir, projectPath), sessionID+".jsonl")
}

// Wire names the package matches in several places.
const (
	roleAssistant   = "assistant"
	typeAttachment  = "attachment"
	blockText       = "text"
	blockToolResult = "tool_result"
	blockToolUse    = "tool_use"
	roleUser        = "user"
)

// Field order in every struct below is the key order cc-session-io writes (chunk-7JUXR4CP.js: baseFields at 262-281,
// addUserMessage, addAssistantMessage, addAttachment), so encoding/json reproduces JSON.stringify output.

// Base holds the fields shared by user, assistant and attachment records.
type Base struct {
	UUID        string  `json:"uuid"`
	ParentUUID  *string `json:"parentUuid"`
	SessionID   string  `json:"sessionId"`
	Timestamp   string  `json:"timestamp"`
	IsSidechain bool    `json:"isSidechain"`
	Cwd         string  `json:"cwd"`
	UserType    string  `json:"userType"`
	Version     string  `json:"version"`
	GitBranch   string  `json:"gitBranch"`
	Slug        string  `json:"slug"`
	Entrypoint  string  `json:"entrypoint"`
}

// Message is an API-shaped message; Content is a string or a []Block.
type Message struct {
	Role    string `json:"role"`
	Content any    `json:"content"`
}

// UserRecord is a "user" line.
type UserRecord struct {
	Type string `json:"type"`
	//nolint:embeddedstructfieldcheck // the field order follows the key order of the wire format
	Base
	Message Message `json:"message"`
}

// Usage is the zeroed token usage the library writes.
type Usage struct {
	InputTokens  int `json:"input_tokens"`  //nolint:tagliatelle // wire format of the Claude Code CLI
	OutputTokens int `json:"output_tokens"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

// AssistantMessage is the payload of an assistant record.
type AssistantMessage struct {
	ID           string  `json:"id"`
	Type         string  `json:"type"`
	Role         string  `json:"role"`
	Model        string  `json:"model"`
	Content      []Block `json:"content"`
	StopReason   string  `json:"stop_reason"`   //nolint:tagliatelle // wire format of the Claude Code CLI
	StopSequence *string `json:"stop_sequence"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Usage        Usage   `json:"usage"`
}

// AssistantRecord is an "assistant" line.
type AssistantRecord struct {
	Type string `json:"type"`
	//nolint:embeddedstructfieldcheck // the field order follows the key order of the wire format
	Base
	RequestID string           `json:"requestId"`
	Message   AssistantMessage `json:"message"`
}

// AttachmentRecord is an "attachment" line; the attachment precedes the base fields, as in addAttachment.
type AttachmentRecord struct {
	Type       string         `json:"type"`
	Attachment map[string]any `json:"attachment"`
	//nolint:embeddedstructfieldcheck // the field order follows the key order of the wire format
	Base
}

// ImportAttachment positions an attachment after the message at AfterIndex.
type ImportAttachment struct {
	AfterIndex int
	Attachment map[string]any
}

// RawRecord is a record read from disk and re-emitted verbatim.
type RawRecord = json.RawMessage

// Block is a content block: one of the *Block types below.
type Block interface{ blockType() string }

// TextBlock is a text content block.
type TextBlock struct {
	Type string `json:"type"`
	Text string `json:"text"`
}

// ThinkingBlock is a thinking block with its signature.
type ThinkingBlock struct {
	Type      string `json:"type"`
	Thinking  string `json:"thinking"`
	Signature string `json:"signature"`
}

// ToolUseBlock is a tool_use block.
type ToolUseBlock struct {
	Type  string `json:"type"`
	ID    string `json:"id"`
	Name  string `json:"name"`
	Input any    `json:"input"`
}

// RawBlock is a tool_result block carried verbatim, key order included, as Claude Code recorded it (a rewrite reuses
// the block it sent, which a prompt-cache match depends on). It marshals as the bytes it holds.
type RawBlock json.RawMessage

// MarshalJSON returns the held bytes unchanged.
func (r RawBlock) MarshalJSON() ([]byte, error) { return json.RawMessage(r).MarshalJSON() }

// ToolResultBlock content is a string or a []Block.
type ToolResultBlock struct {
	Type      string `json:"type"`
	ToolUseID string `json:"tool_use_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Content   any    `json:"content"`
	IsError   bool   `json:"is_error,omitempty"` //nolint:tagliatelle // wire format of the Claude Code CLI
}

// ImageSource is an image block's base64 data or URL.
type ImageSource struct {
	Type      string `json:"type"`
	MediaType string `json:"media_type,omitempty"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Data      string `json:"data,omitempty"`
	URL       string `json:"url,omitempty"`
}

// ImageBlock is an image content block.
type ImageBlock struct {
	Type   string      `json:"type"`
	Source ImageSource `json:"source"`
}

func (RawBlock) blockType() string        { return blockToolResult }
func (TextBlock) blockType() string       { return blockText }
func (ThinkingBlock) blockType() string   { return "thinking" }
func (ToolUseBlock) blockType() string    { return blockToolUse }
func (ToolResultBlock) blockType() string { return blockToolResult }
func (ImageBlock) blockType() string      { return "image" }

// Port of repairWithOrigin (cc-session-io chunk-7JUXR4CP.js:62-121).

// toolResultID is the tool_use_id of a tool_result block, typed or raw.
func toolResultID(b Block) (string, bool) {
	switch tr := b.(type) {
	case ToolResultBlock:
		return tr.ToolUseID, true
	case RawBlock:
		var head struct {
			ID string `json:"tool_use_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
		}

		_ = json.Unmarshal(tr, &head) // malformed input keeps the zero value

		return head.ID, true
	}

	return "", false
}

const (
	noResultText      = "[no tool result recorded]"
	orphanedResultTxt = "[orphaned tool result removed]"
)

// RepairWithOrigin repairs msgs and reports, for each repaired message, the index of the input message it came from, or
// -1 when it was synthesised.
func RepairWithOrigin(msgs []Message) (repaired []Message, origin []int) { //nolint:cyclop,funlen,gocognit
	repaired = []Message{}
	origin = []int{}

	var pending []string // insertion-ordered set, like the library's Set

	synthetic := func(id string) Block {
		return ToolResultBlock{Type: blockToolResult, ToolUseID: id, Content: noResultText, IsError: true}
	}
	flushPending := func() {
		if len(pending) > 0 {
			blocks := make([]Block, len(pending))
			for i, id := range pending {
				blocks[i] = synthetic(id)
			}

			repaired = append(repaired, Message{Role: roleUser, Content: blocks})
			origin = append(origin, -1)
		}

		pending = nil
	}

	for index, msg := range msgs {
		blocks, isArray := msg.Content.([]Block)
		if msg.Role == roleAssistant {
			flushPending()
			// Every string id counts, "" included, as in the library.
			for _, b := range blocks {
				if tu, ok := b.(ToolUseBlock); ok && !slices.Contains(pending, tu.ID) {
					pending = append(pending, tu.ID)
				}
			}

			repaired = append(repaired, msg)
			origin = append(origin, index)

			continue
		}

		hasToolResults := false

		for _, b := range blocks {
			if b.blockType() == blockToolResult {
				hasToolResults = true
			}
		}

		if pending == nil && !hasToolResults {
			repaired = append(repaired, msg)
			origin = append(origin, index)

			continue
		}

		input := blocks
		if text, ok := msg.Content.(string); ok && !isArray && text != "" {
			input = []Block{TextBlock{Type: blockText, Text: text}}
		}

		var (
			provided []string
			kept     []Block
		)

		for _, b := range input {
			id, ok := toolResultID(b)
			if !ok {
				kept = append(kept, b)
			} else if slices.Contains(pending, id) {
				provided = append(provided, id)
				kept = append(kept, b)
			}
		}

		if pending != nil {
			var missing []Block

			for _, id := range pending {
				if !slices.Contains(provided, id) {
					missing = append(missing, synthetic(id))
				}
			}

			kept = append(missing, kept...)
			pending = nil
		}

		if len(kept) == 0 {
			if len(repaired) == 0 {
				repaired = append(
					repaired, Message{Role: roleUser, Content: []Block{TextBlock{Type: blockText, Text: orphanedResultTxt}}},
				)
				origin = append(origin, -1)
			}

			continue
		}

		msg.Content = kept
		repaired = append(repaired, msg)
		origin = append(origin, index)
	}

	flushPending()

	return repaired, origin
}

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
		sessionID: id, path: SessionPath(o.ClaudeDir, projectPath, id), slug: slug, cwd: cwd,
		version: orDefault(o.Version, defaultVersion), gitBranch: orDefault(o.GitBranch, defaultGitBranch),
		model: orDefault(o.Model, defaultModel), nextTimestamp: time.Now().UTC().Truncate(time.Millisecond),
	}, nil
}

// recordHead is the part of a record the chain check reads.
type recordHead struct {
	UUID       string  `json:"uuid"`
	ParentUUID *string `json:"parentUuid"`
	SessionID  string  `json:"sessionId"`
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
