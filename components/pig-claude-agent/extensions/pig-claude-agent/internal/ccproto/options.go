package ccproto

import (
	"bytes"
	"encoding/json"
	"strconv"
	"strings"
)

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
// TestBuildArgs_OrderMatchesTheSDK).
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
