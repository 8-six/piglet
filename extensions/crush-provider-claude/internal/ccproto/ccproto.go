// Package ccproto builds the pure parts of the Claude Code process client: executable resolution, argv, environment and
// the initialize frame.
package ccproto

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"
)

// sdkVersion is the Node Agent SDK version whose behaviour is mirrored.
const sdkVersion = "0.3.310"

// CCChildEnv is applied to every Claude Code child (index.ts CC_CHILD_ENV, plus the entries pi-claude-bridge added in
// f502f5d and 2edde93, and CLAUDE_CODE_DISABLE_FEATURE_FLAGS, which is this port's own).
var CCChildEnv = map[string]string{ //nolint:gochecknoglobals // read-only table
	"ENABLE_CLAUDEAI_MCP_SERVERS": "0",
	"DISABLE_AUTO_COMPACT":        "1",
	"CLAUDE_CODE_ELEGANT_MEADOW":  "0",
	// On Opus 5.5, Fable 5.1, Mythos 5.1 and Sonnet 5.5, Claude Code adds "The user hasn't heard from you in a
	// while..." after 5 assistant messages with no visible text.
	"CLAUDE_CODE_SILENT_TURN_REMINDER": "0",
	// Claude Code cuts MCP tool descriptions mid-sentence at 4096 chars; 16384 is its own larger limit.
	"CLAUDE_CODE_MAX_MCP_DESCRIPTION_LENGTH": "16384",
	// A resumed session that ends at a tool result reads to Claude Code as an interrupted turn, and behind a server
	// flag it inserts a "Continue from where you left off." user message ahead of PiG's prompt.
	"CLAUDE_CODE_RESUME_INTERRUPTED_TURN_MAX_AGE_MS": "1",
	// No GrowthBook feature flags or experiments (tengu_*): every flag takes its built-in default, and the cached
	// assignments in ~/.claude.json are not read either.
	"CLAUDE_CODE_DISABLE_FEATURE_FLAGS": "1",
}

// parentSessionVars are set by Claude Code on its own child processes, or exported by that parent.
var parentSessionVars = []string{ //nolint:gochecknoglobals // read-only table
	"CLAUDECODE", "CLAUDE_CODE_CHILD_SESSION", "CLAUDE_CODE_SESSION_ID", "CLAUDE_CODE_SESSION_ATTENDED",
	"CLAUDE_PID", "CLAUDE_EFFORT", "TRACEPARENT", "CLAUDE_CODE_INVOKED_SKILLS", "CLAUDE_ENV_FILE",
	"CLAUDE_CODE_ENTRYPOINT", "CLAUDE_AGENT_SDK_VERSION", "CLAUDE_CODE_EXECPATH",
	"CLAUDE_CODE_SSE_PORT", "CLAUDE_CODE_MESSAGING_SOCKET", "CLAUDE_CODE_MESSAGING_TOKEN",
}

// ExtraArg is one extraArgs entry; a nil Value emits the bare flag.
type ExtraArg struct {
	Key   string
	Value *string
}

// Options describes one Claude Code child process.
type Options struct {
	// Owner identifies the extension instance that starts the child, for ShutdownOwner.
	Owner any

	Executable, Cwd string
	Env             []string // extra entries appended to the base environment by BuildEnv
	// Model is the SDK's model option (--model=<id>).
	Model, Effort, Resume string
	// ForkSession and ResumeSessionAt fork Resume at a record uuid into a new session (the SDK's forkSession and
	// resumeSessionAt); SessionID names a fresh launch's or a fork's target session (the SDK's sessionId; CC rejects it
	// beside a plain resume).
	ForkSession     bool
	ResumeSessionAt string
	SessionID       string
	// ThinkingDisabled is the SDK's thinking:{type:"disabled"} (--thinking=disabled): PiG sends no reasoning level when
	// thinking is off, and Claude Code would otherwise apply its own default.
	ThinkingDisabled                      bool
	MaxTurns                              int
	StrictMcpConfig, NoSessionPersistence bool
	IncludePartialMessages                bool
	Tools                                 []string
	ToolsSet                              bool
	SettingSources                        []string
	SettingSourcesSet                     bool
	AllowedTools, DisallowedTools         []string
	PermissionMode                        string
	Settings                              map[string]any
	DebugFile                             string
	SDKMcpServers                         []string
	AppendSystemPrompt                    string
	SystemPrompt                          string // sent in initialize as a one-element array when SystemPromptSet
	SystemPromptSet                       bool
	Skills                                []string // nil is omitted from initialize; non-nil (even empty) is sent
	ExtraArgs                             []ExtraArg
}

// sdkOption mirrors the SDK helper Oy: two tokens, or one k=v token when the value is longer than "-" and starts with
// "-".
func sdkOption(key, value string) []string {
	if len(value) > 1 && strings.HasPrefix(value, "-") {
		return []string{key + "=" + value}
	}

	return []string{key, value}
}

// BuildArgs returns the argv in the order the Node SDK 0.3.310 emits it for the options the bridge uses (pinned by
// testdata/sdk-argv-snapshot.json).
func BuildArgs(o Options) []string { //nolint:cyclop,funlen,gocognit // port of the reference
	args := []string{"--output-format", "stream-json", "--verbose", "--input-format", "stream-json"}
	if o.ThinkingDisabled {
		args = append(args, "--thinking=disabled")
	}

	if o.Effort != "" {
		args = append(args, "--effort="+o.Effort)
	}

	if o.MaxTurns > 0 {
		args = append(args, "--max-turns="+strconv.Itoa(o.MaxTurns))
	}

	if o.Model != "" {
		args = append(args, "--model="+o.Model)
	}

	if o.DebugFile != "" {
		args = append(args, "--debug-file="+o.DebugFile)
	}

	if o.Resume != "" {
		args = append(args, "--resume="+o.Resume)
	}

	if o.ForkSession {
		args = append(args, "--fork-session")
	}

	if o.ResumeSessionAt != "" {
		args = append(args, "--resume-session-at="+o.ResumeSessionAt)
	}

	if o.SessionID != "" {
		args = append(args, "--session-id="+o.SessionID)
	}

	if len(o.AllowedTools) > 0 {
		args = append(args, "--allowedTools="+strings.Join(o.AllowedTools, ","))
	}

	if len(o.DisallowedTools) > 0 {
		args = append(args, "--disallowedTools="+strings.Join(o.DisallowedTools, ","))
	}

	if o.ToolsSet {
		args = append(args, "--tools="+strings.Join(o.Tools, ","))
	}

	if o.SettingSourcesSet {
		args = append(args, "--setting-sources="+strings.Join(o.SettingSources, ","))
	}

	if o.StrictMcpConfig {
		args = append(args, "--strict-mcp-config")
	}

	if o.PermissionMode != "" {
		args = append(args, "--permission-mode="+o.PermissionMode)
	}

	if o.IncludePartialMessages {
		args = append(args, "--include-partial-messages")
	}

	if o.NoSessionPersistence {
		args = append(args, "--no-session-persistence")
	}

	for _, e := range o.ExtraArgs {
		if e.Value == nil {
			args = append(args, "--"+e.Key)
		} else {
			args = append(args, sdkOption("--"+e.Key, *e.Value)...)
		}
	}

	if len(o.Settings) > 0 {
		args = append(args, sdkOption("--settings", settingsJSON(o.Settings))...)
	}

	return args
}

// settingsJSON matches JSON.stringify: compact, no HTML escaping (map keys are sorted by encoding/json).
func settingsJSON(settings map[string]any) string {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	//nolint:errchkjson // plain values, so encoding cannot fail
	_ = enc.Encode(settings) // the bridge's settings are bools, strings and string lists, which cannot fail to encode

	return strings.TrimSuffix(buf.String(), "\n")
}

// BuildEnv returns the child environment: base plus o.Env, minus NODE_OPTIONS, DEBUG, TRACEPARENT and TRACESTATE (and
// parentSessionVars when CLAUDECODE is set), with the SDK identity variables added when unset, then CCChildEnv,
// CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1 (the TypeScript sets it for the child only since e93d51d; before, on
// process.env at load) and PI_CODING_AGENT=true.
func BuildEnv(base []string, o Options) []string { //nolint:cyclop,funlen,gocognit // port of the reference
	strip := map[string]bool{"NODE_OPTIONS": true, "DEBUG": true, "TRACEPARENT": true, "TRACESTATE": true}

	if slices.ContainsFunc(base, func(kv string) bool {
		k, v, _ := strings.Cut(kv, "=")

		return k == "CLAUDECODE" && v != ""
	}) {
		for _, k := range parentSessionVars {
			strip[k] = true
		}
	}

	overrides := make([]string, 0, len(o.Env))
	for _, kv := range o.Env {
		if k, v, _ := strings.Cut(kv, "="); v == "" {
			strip[k] = true
		} else {
			overrides = append(overrides, kv)
		}
	}

	inherited := slices.Concat(base, overrides)

	env := make([]string, 0, len(inherited)+extraEnvVars)
	for _, kv := range inherited {
		if !strip[strings.SplitN(kv, "=", keyValueParts)[0]] {
			env = append(env, kv)
		}
	}
	// As the SDK: the entry point and version are set when their exact-case key is missing or empty (`if (!env.X)`),
	// the session-state flag when no key matches it case-insensitively.
	value := func(key string) (v string) {
		for _, kv := range env {
			if k, val, _ := strings.Cut(kv, "="); k == key {
				v = val // the last duplicate wins
			}
		}

		return v
	}
	if value("CLAUDE_CODE_ENTRYPOINT") == "" {
		env = append(env, "CLAUDE_CODE_ENTRYPOINT=sdk-ts")
	}

	if value("CLAUDE_AGENT_SDK_VERSION") == "" {
		env = append(env, "CLAUDE_AGENT_SDK_VERSION="+sdkVersion)
	}

	if !slices.ContainsFunc(env, func(kv string) bool {
		k, _, _ := strings.Cut(kv, "=")

		return strings.EqualFold(k, "CLAUDE_CODE_SDK_READS_SESSION_STATE")
	}) {
		env = append(env, "CLAUDE_CODE_SDK_READS_SESSION_STATE=1")
	}

	keys := make([]string, 0, len(CCChildEnv))
	for k := range CCChildEnv {
		keys = append(keys, k)
	}

	slices.Sort(keys)

	for _, k := range keys {
		env = append(env, k+"="+CCChildEnv[k])
	}

	return append(env, "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1", "PI_CODING_AGENT=true")
}

// BuildInitialize returns the initialize control request as one JSON object without newline, with the key order the
// Node SDK writes. sdkMcpServers is omitted when there are none; no hooks are sent.
func BuildInitialize(o Options, requestID string) []byte {
	type request struct {
		Subtype            string   `json:"subtype"`
		SystemPrompt       []string `json:"systemPrompt,omitempty"`
		SDKMcpServers      []string `json:"sdkMcpServers,omitempty"`
		AppendSystemPrompt string   `json:"appendSystemPrompt,omitempty"`
		// Skills holds o.Skills only when non-nil, so an empty list is still sent.
		Skills any `json:"skills,omitempty"`
	}

	r := request{Subtype: "initialize", SDKMcpServers: o.SDKMcpServers, AppendSystemPrompt: o.AppendSystemPrompt}
	if o.SystemPromptSet {
		r.SystemPrompt = []string{o.SystemPrompt}
	}

	if o.Skills != nil {
		r.Skills = o.Skills
	}

	frame := struct {
		RequestID string  `json:"request_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
		Type      string  `json:"type"`
		Request   request `json:"request"`
	}{requestID, typeControlRequest, r}

	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	//nolint:errchkjson // plain values, so encoding cannot fail
	_ = enc.Encode(frame) // plain strings and slices cannot fail to encode

	return bytes.TrimSuffix(buf.Bytes(), []byte("\n"))
}

const (
	// extraEnvVars is the room the spawn environment reserves for the variables the bridge sets.
	extraEnvVars = 8
	// keyValueParts splits "KEY=value" into its two parts.
	keyValueParts = 2
)

// frameHead is the part of a stdout frame the transport inspects.
type frameHead struct {
	Type      string          `json:"type"`
	RequestID string          `json:"request_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
	Request   json.RawMessage `json:"request"`
	//nolint:revive // the shape follows the reference
	Response *struct {
		Subtype   string          `json:"subtype"`
		RequestID string          `json:"request_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
		Response  json.RawMessage `json:"response"`
		Error     string          `json:"error"`
	} `json:"response"`
}

type controlResult struct {
	payload json.RawMessage
	err     error
}

// newRequestID mirrors Math.random().toString(36).slice(2, 15): up to 13 base36 characters.
func newRequestID() string { return strconv.FormatUint(rand.Uint64(), 36) } //nolint:gosec

func marshalFrame(v any) ([]byte, error) {
	var buf bytes.Buffer

	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)

	err := enc.Encode(v)
	if err != nil {
		return nil, err
	}

	return bytes.TrimSuffix(buf.Bytes(), []byte("\n")), nil
}

func (p *Process) writeJSON(v any) error {
	line, err := marshalFrame(v)
	if err != nil {
		return err
	}

	return p.write(line)
}

// register reserves a response slot for an outbound request id.
func (p *Process) register(id string) (chan controlResult, error) {
	p.mu.Lock()
	defer p.mu.Unlock()

	if p.stdoutClosed {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return nil, errors.New("claude process closed")
	}

	ch := make(chan controlResult, 1)
	p.pending[id] = ch

	return ch, nil
}

func (p *Process) unregister(id string) {
	p.mu.Lock()
	delete(p.pending, id)
	p.mu.Unlock()
}

// request sends a control request and waits for its response; on ctx cancellation it sends control_cancel_request.
func (p *Process) request(ctx context.Context, request any) (json.RawMessage, error) {
	id := newRequestID()

	ch, err := p.register(id)
	if err != nil {
		return nil, err
	}

	err = p.writeJSON(map[string]any{fieldType: typeControlRequest, fieldRequestID: id, "request": request})
	if err != nil {
		p.unregister(id)

		return nil, err
	}

	select {
	case r := <-ch:
		return r.payload, r.err
	case <-ctx.Done():
		p.unregister(id)
		// The process may have exited; its exit is reported by the reader.
		_ = p.writeJSON(map[string]any{fieldType: "control_cancel_request", fieldRequestID: id})

		return nil, ctx.Err()
	}
}

// deliver hands a control_response to its waiter; responses with ids that are not ours (CLI echoes) are dropped.
func (p *Process) deliver(h frameHead) {
	if h.Response == nil {
		return
	}

	p.mu.Lock()
	ch, ok := p.pending[h.Response.RequestID]
	delete(p.pending, h.Response.RequestID)
	p.mu.Unlock()

	if !ok {
		return
	}

	if h.Response.Subtype == fieldError {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		ch <- controlResult{err: errors.New(h.Response.Error)}

		return
	}

	ch <- controlResult{payload: h.Response.Response}
}

// failPending rejects every outstanding request once stdout is gone.
func (p *Process) failPending() {
	p.mu.Lock()
	pending := p.pending
	p.pending = map[string]chan controlResult{}
	p.stdoutClosed = true
	p.mu.Unlock()

	for _, ch := range pending {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		ch <- controlResult{err: errors.New("claude process closed before responding")}
	}
}

// Interrupt sends the interrupt control request and returns the raw response payload.
func (p *Process) Interrupt(ctx context.Context) (json.RawMessage, error) {
	return p.request(ctx, map[string]any{fieldSubtype: "interrupt", "cancel_queued": true})
}

// Usage sends get_usage and returns the raw /usage payload: the plan's labelled limit rows, among others.
func (p *Process) Usage(ctx context.Context) (json.RawMessage, error) {
	return p.request(ctx, map[string]any{fieldSubtype: "get_usage", "skip_behaviors": true})
}

func (p *Process) sendSuccess(id string, payload any) {
	_ = p.writeJSON(map[string]any{fieldType: typeControlResponse, fieldResponse: map[string]any{
		fieldSubtype: "success", fieldRequestID: id, fieldResponse: payload,
	}})
}

func (p *Process) sendError(id, text string) {
	_ = p.writeJSON(map[string]any{fieldType: typeControlResponse, fieldResponse: map[string]any{
		fieldSubtype: fieldError, fieldRequestID: id, fieldError: text,
	}})
}

// serveRequest starts a goroutine for one inbound control request; duplicate in-flight ids are ignored.
func (p *Process) serveRequest(h frameHead) {
	p.mu.Lock()
	if _, dup := p.inflight[h.RequestID]; dup {
		p.mu.Unlock()

		return
	}

	if p.stopping {
		p.mu.Unlock()

		return
	}

	ctx, cancel := context.WithCancel(context.Background())
	p.inflight[h.RequestID] = cancel
	p.mu.Unlock()

	go func() {
		defer func() {
			cancel()
			p.mu.Lock()
			delete(p.inflight, h.RequestID)
			p.mu.Unlock()
		}()
		// A panicking handler must not kill the host process; Claude Code is answered instead of left waiting.
		defer func() {
			if r := recover(); r != nil {
				p.sendError(h.RequestID, fmt.Sprintf("claude-bridge: panic serving control request: %v", r))
			}
		}()

		p.handleRequest(ctx, h)
	}()
}

// cancelAll cancels every in-flight control request and refuses new ones. It is the end of the process's lifetime.
func (p *Process) cancelAll() {
	p.mu.Lock()
	p.stopping = true

	for _, cancel := range p.inflight {
		cancel()
	}
	p.mu.Unlock()
}

func (p *Process) cancelInflight(id string) {
	p.mu.Lock()
	cancel := p.inflight[id]
	p.mu.Unlock()

	if cancel != nil {
		cancel()
	}
}

func (p *Process) handleRequest(ctx context.Context, h frameHead) {
	var req struct {
		Subtype    string          `json:"subtype"`
		ServerName string          `json:"server_name"` //nolint:tagliatelle // wire format of the Claude Code CLI
		Message    json.RawMessage `json:"message"`
		CallbackID string          `json:"callback_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
	}

	err := json.Unmarshal(h.Request, &req)
	if err != nil {
		p.sendError(h.RequestID, "Invalid control request: "+err.Error())

		return
	}

	switch req.Subtype {
	case "mcp_message":
		p.handleMcp(ctx, h.RequestID, req.ServerName, req.Message)
	case "elicitation":
		p.sendSuccess(h.RequestID, map[string]string{"action": "decline"})
	case "can_use_tool":
		p.sendError(h.RequestID, "canUseTool callback is not provided.")
	case "hook_callback":
		p.sendError(h.RequestID, "No hook callback found for ID: "+req.CallbackID)
	case "request_user_dialog", "remote_tool_call", "remote_plumbing_call", "remote_tools_probe",
		"remote_tools_reannounce":
		// left unanswered, as the SDK leaves them (reference 2 and 2.7)
	default:
		p.sendError(h.RequestID, "Unsupported control request subtype: "+req.Subtype)
	}
}

func (p *Process) handleMcp(ctx context.Context, id, server string, message json.RawMessage) {
	if p.handlers.OnMcpMessage == nil {
		p.sendError(id, "SDK MCP server not found: "+server)

		return
	}

	reply, hasReply, err := p.handlers.OnMcpMessage(ctx, server, message)
	switch {
	case err != nil:
		p.sendError(id, err.Error())
	case hasReply:
		p.sendSuccess(id, map[string]json.RawMessage{"mcp_response": reply})
	default:
		p.sendSuccess(id, map[string]json.RawMessage{"mcp_response": json.RawMessage(`{"jsonrpc":"2.0","result":{},"id":0}`)})
	}
}

// MinVersion is the oldest Claude Code CLI the bridge supports.
const MinVersion = "2.1.310"

// ResolveExecutable returns the configured path, else the claude found on PATH.
func ResolveExecutable(configured string) (string, error) {
	if configured != "" {
		return configured, nil
	}

	path, err := exec.LookPath("claude")
	if err != nil {
		return "", fmt.Errorf(
			"claude executable not found on PATH; install Claude Code or set provider.pathToClaudeCodeExecutable: %w", err,
		)
	}

	return path, nil
}

// commandLine is how exe runs with args: a .js, .mjs or .ts entry point through node, as the SDK does.
func commandLine(exe string, args ...string) (string, []string, error) {
	switch filepath.Ext(exe) {
	case ".js", ".mjs", ".ts":
		node, err := exec.LookPath("node")
		if err != nil {
			return "", nil, fmt.Errorf("%s is a script and needs node, which is not on PATH: %w", exe, err)
		}

		return node, append([]string{exe}, args...), nil
	}

	return exe, args, nil
}

var semverRE = regexp.MustCompile(`^\s*(\d+\.\d+\.\d+)`)

// VersionTimeout bounds `claude --version`: a binary that never answers must not hang the turn.
var VersionTimeout = 10 * time.Second //nolint:gochecknoglobals // read-only table

// Version runs `<exe> --version` and returns the leading semver ("2.1.310 (Claude Code)" gives "2.1.310").
func Version(ctx context.Context, exe string) (string, error) {
	probe, cancel := context.WithTimeout(ctx, VersionTimeout)
	defer cancel()

	name, args, err := commandLine(exe, "--version")
	if err != nil {
		return "", err
	}

	//nolint:gosec // G204: the executable is the configured Claude Code CLI
	cmd := exec.CommandContext(probe, name, args...)
	// A grandchild can keep stdout open after the kill; stop waiting for it.
	cmd.WaitDelay = time.Second
	out, err := cmd.Output()

	if ctx.Err() != nil {
		return "", ctx.Err()
	}

	if probe.Err() != nil {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return "", fmt.Errorf("run %s --version: no answer within %s", exe, VersionTimeout)
	}

	if err != nil {
		return "", fmt.Errorf("run %s --version: %w", exe, err)
	}

	m := semverRE.FindStringSubmatch(string(out))
	if m == nil {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return "", fmt.Errorf("parse %s --version output %q: no leading semver", exe, strings.TrimSpace(string(out)))
	}

	return m[1], nil
}

// AuthStatusTimeout bounds `claude auth status`: it runs while the extension loads, which must not hang.
var AuthStatusTimeout = 5 * time.Second //nolint:gochecknoglobals // read-only table

// SubscriptionTypeIn is SubscriptionType for the login kept in configDir (CLAUDE_CONFIG_DIR); "" uses the process's own
// (pigpen addition for account profiles).
func SubscriptionTypeIn(ctx context.Context, exe, configDir string) (string, error) {
	probe, cancel := context.WithTimeout(ctx, AuthStatusTimeout)
	defer cancel()

	name, args, err := commandLine(exe, "auth", "status", "--json")
	if err != nil {
		return "", err
	}

	//nolint:gosec // G204: the executable is the configured Claude Code CLI
	cmd := exec.CommandContext(probe, name, args...)

	cmd.WaitDelay = time.Second
	if configDir != "" {
		cmd.Env = append(os.Environ(), "CLAUDE_CONFIG_DIR="+configDir)
	}
	// Logged out exits non-zero but still prints the JSON, so the output decides.
	out, runErr := cmd.Output()

	var status struct {
		SubscriptionType string `json:"subscriptionType"`
	}

	err = json.Unmarshal(out, &status)
	if err != nil {
		return "", fmt.Errorf(
			"run %s auth status --json: %w (output %q)", exe, errors.Join(runErr, err), strings.TrimSpace(string(out)),
		)
	}

	return status.SubscriptionType, nil
}

// OlderThan reports whether version is numerically older than minimum; unparsable input is not older.
func OlderThan(version, minimum string) bool {
	a, okA := parseSemver(version)

	b, okB := parseSemver(minimum)
	if !okA || !okB {
		return false
	}

	for i := range a {
		if a[i] != b[i] {
			return a[i] < b[i]
		}
	}

	return false
}

func parseSemver(s string) ([3]int, bool) {
	var v [3]int

	m := semverRE.FindStringSubmatch(s)
	if m == nil {
		return v, false
	}

	for i, p := range strings.Split(m[1], ".") {
		v[i], _ = strconv.Atoi(p)
	}

	return v, true
}

// Wire names the package matches in several places.
const (
	fieldType           = "type"
	fieldRequestID      = "request_id"
	fieldResponse       = "response"
	typeControlRequest  = "control_request"
	typeControlResponse = "control_response"
	fieldError          = "error"
	fieldSubtype        = "subtype"
)

// UserMessage is one user turn in streaming-input mode (reference section 4).
type UserMessage struct {
	Content  any
	Priority string
	UUID     string
}

// MarshalJSON emits the SDKUserMessage wire shape; Priority and UUID are omitted when empty.
func (m UserMessage) MarshalJSON() ([]byte, error) {
	type message struct {
		Role    string `json:"role"`
		Content any    `json:"content"`
	}

	return json.Marshal(struct {
		Type            string  `json:"type"`
		SessionID       string  `json:"session_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
		Message         message `json:"message"`
		ParentToolUseID *string `json:"parent_tool_use_id"` //nolint:tagliatelle // wire format of the Claude Code CLI
		Priority        string  `json:"priority,omitempty"`
		UUID            string  `json:"uuid,omitempty"`
	}{"user", "", message{"user", m.Content}, nil, m.Priority, m.UUID})
}

// CloseGrace is how long Close waits after ending stdin before SIGTERM; KillGrace is the wait before SIGKILL.
var (
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	CloseGrace = 2 * time.Second
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	KillGrace = 5 * time.Second
	// DrainGrace bounds how long the pipes may stay open after the child exits (a grandchild can inherit them).
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	DrainGrace = 200 * time.Millisecond
)

const stderrTailChars = 2048

// Handlers are the consumer callbacks; both are optional.
type Handlers struct {
	OnMcpMessage func(ctx context.Context, serverName string, message json.RawMessage) (json.RawMessage, bool, error)
	OnStderr     func(chunk string)
}

// Client is the process surface the bridge consumes.
type Client interface {
	Frames() <-chan json.RawMessage
	WriteUser(msg UserMessage) error
	EndInput() error
	Interrupt(ctx context.Context) (json.RawMessage, error)
	Usage(ctx context.Context) (json.RawMessage, error)
	Close(ctx context.Context) error
	Wait() error
	StderrTail() string
	Done() <-chan struct{}
}

// Spawn is the injection point the bridge uses to start a Client.
//
//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
var Spawn = func(ctx context.Context, o Options, h Handlers) (Client, error) { return Start(ctx, o, h) }

var (
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	trackedMu sync.Mutex
	// tracked maps each running child to the Options.Owner that started it.
	//nolint:gochecknoglobals // a read-only table, or a seam the tests replace
	tracked = map[*Process]any{}
)

// ShutdownOwner kills the children started with Options.Owner == owner.
func ShutdownOwner(owner any) {
	if owner == nil {
		return
	}

	trackedMu.Lock()
	defer trackedMu.Unlock()

	for p, o := range tracked {
		if o == owner {
			_ = p.cmd.Process.Kill() // the process may have exited already
		}
	}
}

// Process is one running Claude Code child.
type Process struct {
	cmd      *exec.Cmd
	handlers Handlers

	wmu        sync.Mutex // serializes stdin writes; held across a blocked Write, so never taken by Close
	fmu        sync.Mutex // guards stdinEnded, closed; never held across I/O
	stdin      io.WriteCloser
	stdout     io.ReadCloser
	stderr     io.ReadCloser
	stdinEnded bool
	closed     bool

	mu           sync.Mutex // guards pending, inflight, stopping, stdoutClosed, tail, waitErr
	pending      map[string]chan controlResult
	inflight     map[string]context.CancelFunc
	stdoutClosed bool
	stopping     bool // set by cancelAll; no control request starts after it
	tail         []rune
	waitErr      error

	qmu       sync.Mutex // guards queue, eof
	queue     []json.RawMessage
	eof       bool
	wake      chan struct{}
	frames    chan json.RawMessage
	abandon   chan struct{}
	abandonMu sync.Once
	closeOnce sync.Once

	stdoutDone, stderrDone chan struct{}
	done                   chan struct{}
}

// Start spawns the child, writes initialize first and returns once its response arrives.
func Start(ctx context.Context, o Options, h Handlers) (*Process, error) { //nolint:funlen // port of the reference
	name, args, err := commandLine(o.Executable, BuildArgs(o)...)
	if err != nil {
		return nil, err
	}

	//nolint:gosec,noctx // G204: the executable is the configured Claude Code CLI; the process runs to completion
	cmd := exec.Command(name, args...)
	cmd.Dir = o.Cwd
	cmd.Env = BuildEnv(os.Environ(), o)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("claude stdin: %w", err)
	}

	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("claude stdout: %w", err)
	}

	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("claude stderr: %w", err)
	}

	err = cmd.Start()
	if err != nil {
		return nil, fmt.Errorf("spawn %s: %w", o.Executable, err)
	}

	p := &Process{
		cmd: cmd, handlers: h, stdin: stdin, stdout: stdout, stderr: stderr,
		pending: map[string]chan controlResult{}, inflight: map[string]context.CancelFunc{},
		wake: make(chan struct{}, 1), frames: make(chan json.RawMessage), abandon: make(chan struct{}),
		stdoutDone: make(chan struct{}), stderrDone: make(chan struct{}), done: make(chan struct{}),
	}

	trackedMu.Lock()
	tracked[p] = o.Owner
	trackedMu.Unlock()

	//nolint:contextcheck // the call is bounded by the process
	go p.readStdout(stdout)
	go p.readStderr(stderr)
	go p.pump()
	go p.wait()

	id := newRequestID()

	ch, err := p.register(id)
	if err == nil {
		err = p.write(BuildInitialize(o, id))
	}

	if err != nil {
		return nil, p.failStart(err)
	}

	select {
	case r := <-ch:
		if r.err != nil {
			return nil, p.failStart(r.err)
		}

		return p, nil
	case <-ctx.Done():
		return nil, p.failStart(ctx.Err())
	}
}

// failStart tears the child down and, when it exited on its own, appends its exit text (with the stderr tail).
func (p *Process) failStart(err error) error {
	err = fmt.Errorf("initialize: %w", err)
	if p.abort() {
		return err
	}

	werr := p.Wait()
	if werr != nil {
		return fmt.Errorf("%w: %w", err, werr)
	}

	return err
}

// abort gives the child DrainGrace to exit by itself, then kills it and waits for it to be reaped.
func (p *Process) abort() (killed bool) {
	select {
	case <-p.done:
	case <-time.After(DrainGrace):
		_ = p.cmd.Process.Kill() // the process may have exited already
		killed = true

		<-p.done
	}

	p.abandonFrames()

	return killed
}

func (p *Process) abandonFrames() { p.abandonMu.Do(func() { close(p.abandon) }) }

func (p *Process) write(line []byte) error {
	p.wmu.Lock()
	defer p.wmu.Unlock()

	p.fmu.Lock()
	closed, ended := p.closed, p.stdinEnded
	p.fmu.Unlock()

	if closed {
		//nolint:err113 // the text is shown to the user as the reference words it, so it stays unwrapped
		return errors.New("claude process is closed")
	}

	if ended {
		return nil // writes to ended stdin are dropped (reference 1.4)
	}

	_, err := p.stdin.Write(append(slices.Clip(line), '\n'))
	if err != nil {
		return fmt.Errorf("write to claude: %w", err)
	}

	return nil
}

// WriteUser sends one user turn.
func (p *Process) WriteUser(msg UserMessage) error { return p.writeJSON(msg) }

// EndInput closes stdin; later writes are dropped.
func (p *Process) EndInput() error {
	p.fmu.Lock()
	ended := p.stdinEnded
	p.stdinEnded = true
	p.fmu.Unlock()

	if ended {
		return nil
	}

	return p.stdin.Close()
}

// Frames delivers every non-control stdout frame in order and closes on stdout EOF.
func (p *Process) Frames() <-chan json.RawMessage { return p.frames }

// Done is closed once the child has exited.
func (p *Process) Done() <-chan struct{} { return p.done }

// Wait blocks until exit and returns the SDK's exit error texts (nil for exit 0).
func (p *Process) Wait() error {
	<-p.done
	p.mu.Lock()
	defer p.mu.Unlock()

	return p.waitErr
}

// StderrTail returns the last 2048 characters of stderr.
func (p *Process) StderrTail() string {
	p.mu.Lock()
	defer p.mu.Unlock()

	return string(p.tail)
}

// Close ends stdin, then escalates to SIGTERM after CloseGrace and SIGKILL after a further KillGrace.
func (p *Process) Close(ctx context.Context) error {
	p.fmu.Lock()
	p.closed = true
	ended := p.stdinEnded
	p.stdinEnded = true
	p.fmu.Unlock()

	if !ended {
		_ = p.stdin.Close() // outside the lock: closing the pipe also unblocks a pending write
	}

	defer p.abandonFrames()

	for _, step := range []struct {
		wait time.Duration
		sig  syscall.Signal
	}{{CloseGrace, syscall.SIGTERM}, {KillGrace, syscall.SIGKILL}} {
		timer := time.NewTimer(step.wait)
		select {
		case <-p.done:
			timer.Stop()

			return nil
		case <-ctx.Done():
			timer.Stop()
			// Nothing escalates once Close returns, so a caller that stops waiting must not leave the child running.
			_ = p.cmd.Process.Kill()

			return ctx.Err()
		case <-timer.C:
			_ = p.cmd.Process.Signal(step.sig) // the process may have exited already
		}
	}

	select {
	case <-p.done:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func (p *Process) readStdout(r io.Reader) {
	defer close(p.stdoutDone)

	br := bufio.NewReader(r)
	for {
		line, err := br.ReadBytes('\n')
		if line = bytes.TrimSpace(line); len(line) > 0 {
			p.dispatch(line)
		}

		if err != nil {
			break
		}
	}

	p.cancelAll()
	p.failPending()
	p.qmu.Lock()
	p.eof = true
	p.qmu.Unlock()
	p.notify()
}

func (p *Process) dispatch(line []byte) {
	var frame struct {
		Type json.RawMessage `json:"type"`
	}
	if json.Unmarshal(line, &frame) != nil {
		return // non-JSON stdout is ignored (reference 1.4)
	}
	// Only the type is read up front, as the SDK switches on it: a frame whose other fields have unexpected types still
	// reaches Frames. A non-string type is no control frame.
	var typ string

	_ = json.Unmarshal(frame.Type, &typ) // malformed input keeps the zero value
	switch typ {
	case typeControlRequest, typeControlResponse, "control_cancel_request":
		var h frameHead
		if json.Unmarshal(line, &h) != nil {
			return // a control frame whose ids are not strings cannot be paired or answered
		}

		switch typ {
		case typeControlRequest:
			p.serveRequest(h)
		case typeControlResponse:
			p.deliver(h)
		default:
			p.cancelInflight(h.RequestID)
		}
	case "keep_alive", "transcript_mirror":
	default:
		p.qmu.Lock()
		p.queue = append(p.queue, json.RawMessage(line))
		p.qmu.Unlock()
		p.notify()
	}
}

func (p *Process) notify() {
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

func (p *Process) pump() {
	defer close(p.frames)

	for {
		p.qmu.Lock()
		if len(p.queue) > 0 {
			f := p.queue[0]
			p.queue = p.queue[1:]
			p.qmu.Unlock()

			select {
			case p.frames <- f:
			case <-p.abandon:
				return
			}

			continue
		}

		eof := p.eof
		p.qmu.Unlock()

		if eof {
			return
		}

		select {
		case <-p.wake:
		case <-p.abandon:
			return
		}
	}
}

func (p *Process) readStderr(r io.Reader) {
	defer close(p.stderrDone)

	buf := make([]byte, readChunk)

	var carry []byte

	for {
		n, err := r.Read(buf)
		//nolint:gocritic // carry is a fresh copy each round, so data may take its array
		data := append(carry, buf[:n]...)
		cut := completeRunes(data)
		chunk := string(data[:cut])
		carry = append([]byte(nil), data[cut:]...)

		if chunk != "" {
			p.mu.Lock()

			p.tail = append(p.tail, []rune(chunk)...)
			if len(p.tail) > stderrTailChars {
				p.tail = append([]rune(nil), p.tail[len(p.tail)-stderrTailChars:]...)
			}
			p.mu.Unlock()
			p.forwardStderr(chunk)
		}

		if err != nil {
			return
		}
	}
}

// forwardStderr hands chunk to the consumer; a panic there is dropped so the reader keeps draining stderr.
func (p *Process) forwardStderr(chunk string) {
	if p.handlers.OnStderr == nil {
		return
	}

	defer func() { _ = recover() }()

	p.handlers.OnStderr(chunk)
}

// wait reaps the child, gives the pipes DrainGrace to reach EOF (a grandchild may hold them open), then publishes the
// exit error and closes done.
func (p *Process) wait() { //nolint:revive // reference shape
	state, err := p.cmd.Process.Wait()
	timer := time.AfterFunc(DrainGrace, p.closeReaders)
	<-p.stdoutDone
	<-p.stderrDone
	timer.Stop()
	p.closeReaders()
	_ = p.stdin.Close() // nothing to do if close fails during teardown
	p.cancelAll()
	trackedMu.Lock()
	delete(tracked, p)
	trackedMu.Unlock()
	p.mu.Lock()
	p.waitErr = p.exitError(state, err)
	p.mu.Unlock()
	close(p.done)
}

// closeReaders closes the pipe read ends exactly once (cmd.Wait is not used, so nothing else does).
func (p *Process) closeReaders() {
	p.closeOnce.Do(func() { _ = p.stdout.Close(); _ = p.stderr.Close() })
}

// exitError renders the SDK's texts; the caller holds p.mu.
func (p *Process) exitError(state *os.ProcessState, err error) error {
	if err != nil {
		return fmt.Errorf("wait for claude: %w", err)
	}

	if state.Success() {
		return nil
	}

	if ws, ok := state.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
		return fmt.Errorf("Claude Code process terminated by signal %s", signalName(ws.Signal()))
	}

	//nolint:err113,staticcheck // the user sees this text as the reference words it, so it stays unwrapped
	return fmt.Errorf("Claude Code process exited with code %d. stderr: %s", state.ExitCode(), string(p.tail))
}

// signalName is the name Node reports for s, or its number for a signal not listed here.
func signalName(s syscall.Signal) string {
	//nolint:exhaustive // every other signal is reported by its number
	switch s {
	case syscall.SIGTERM:
		return "SIGTERM"
	case syscall.SIGKILL:
		return "SIGKILL"
	case syscall.SIGINT:
		return "SIGINT"
	case syscall.SIGHUP:
		return "SIGHUP"
	case syscall.SIGPIPE:
		return "SIGPIPE"
	case syscall.SIGQUIT:
		return "SIGQUIT"
	case syscall.SIGABRT:
		return "SIGABRT"
	case syscall.SIGSEGV:
		return "SIGSEGV"
	case syscall.SIGBUS:
		return "SIGBUS"
	}

	return strconv.Itoa(int(s))
}

// completeRunes returns the length of the prefix of b that does not end inside a multi-byte rune.
func completeRunes(b []byte) int {
	for i := 1; i < utf8.UTFMax && i <= len(b); i++ {
		if utf8.RuneStart(b[len(b)-i]) {
			if !utf8.FullRune(b[len(b)-i:]) {
				return len(b) - i
			}

			break
		}
	}

	return len(b)
}

// readChunk is the size of one read from the child process.
const readChunk = 4096
