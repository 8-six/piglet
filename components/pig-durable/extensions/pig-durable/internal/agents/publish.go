package agents

import (
	"bytes"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/8-six/truffle/extensions/pig-durable/internal/mode"
	"github.com/8-six/truffle/extensions/pig-durable/internal/subagent"
)

const (
	// MaxListed is the most runs the report lists; the live file stays small however long the session is.
	MaxListed = 50
	// ReportRunes is the longest run report kept in the live file.
	ReportRunes = 4000
	// PromptRunes is the longest task prompt kept in the live file.
	PromptRunes = 1000
)

// publish emits the report on the event bus when it changed since the last one.
func (a *agents) publish() {
	defer func() { _ = recover() }() // the session was replaced or reloaded: nothing to publish to

	ctx, ok := a.context()
	if !ok {
		return
	}

	body, err := json.Marshal(a.report())
	if err != nil {
		return
	}

	a.mu.Lock()
	same := bytes.Equal(a.last, body)
	a.last = body
	a.mu.Unlock()

	if same {
		return
	}

	_ = ctx.Events().Emit(AgentsChannel, json.RawMessage(body))
}

// forget drops the last report, so the next publish goes out even when nothing changed.
func (a *agents) forget() {
	a.mu.Lock()
	a.last = nil
	a.mu.Unlock()
}

// report is the published state: the modes, the active one marked, and the runs newest first.
func (a *agents) report() Report {
	cfg := a.settingsNow()
	current := a.primary.CurrentName()

	return Report{
		Mode: current, CycleKey: cfg.CycleKey, BackgroundKey: cfg.BackgroundKey, MaxConcurrent: cfg.Subagents.MaxConcurrent,
		Modes: modeInfos(a.catalogNow().All(), current), Runs: runInfos(a.registry.Snapshots()),
	}
}

// modeInfos are the modes as published, the one named current marked active.
func modeInfos(modes []mode.Mode, current string) []ModeInfo {
	out := make([]ModeInfo, 0, len(modes))

	for _, m := range modes {
		out = append(out, ModeInfo{
			Name: m.Name, Description: m.Description, Role: string(m.Role), Model: m.Model, Thinking: m.Thinking,
			Tools: m.Tools, Denied: m.DisallowedTools, MaxTurns: m.MaxTurns, Source: m.Source,
			Active: mode.Key(m.Name) == mode.Key(current),
		})
	}

	return out
}

// runInfos are the runs as published, newest first, at most [MaxListed].
func runInfos(snaps []subagent.Snapshot) []RunInfo {
	out := make([]RunInfo, 0, min(len(snaps), MaxListed))

	for _, s := range slices.Backward(snaps) {
		if len(out) == MaxListed {
			break
		}

		out = append(out, runInfo(s))
	}

	return out
}

func runInfo(s subagent.Snapshot) RunInfo {
	r := RunInfo{
		ID: s.ID, Mode: s.Mode, Description: s.Description, Status: string(s.Status), Model: s.Model,
		Thinking: s.Thinking, Started: millis(s.Started), Ended: millis(s.Ended), Tool: s.CurrentTool,
		Turns: s.Turns, MaxTurns: s.MaxTurns, Tokens: s.Tokens, Output: s.Output, Background: s.Background,
		Prompt: cut(s.Prompt, PromptRunes), Report: cut(s.Result, ReportRunes),
	}

	if s.Worktree != nil {
		r.Branch, r.Worktree = s.Worktree.Branch, s.Worktree.Path
	}

	if s.Err != nil {
		r.Error = s.Err.Error()
	}

	return r
}

// millis is t as Unix milliseconds, 0 for the zero time.
func millis(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}

	return t.UnixMilli()
}

// cut is s without surrounding space, cut to n runes with an ellipsis.
func cut(s string, n int) string {
	s = strings.TrimSpace(s)

	if r := []rune(s); len(r) > n {
		return string(r[:n]) + glyphEllipsis
	}

	return s
}

// Channels on the event bus. The truffle-core extension relays the report and the pages into the live file.
const (
	// AgentsChannel carries the current agents report.
	AgentsChannel = "truffle:agents"
	// AgentsRequest asks the extension to publish its report again.
	AgentsRequest = "truffle:agents:request" // asks for the report again
)

// Names of what pig-agents puts into PiG: the commands, the tools, the flag and the custom messages.
const (
	// SwitchCommand selects a primary mode.
	SwitchCommand = "agent"
	// StopCommand stops a subagent run.
	StopCommand = "agent-stop"
	// CleanCommand removes finished runs’ worktrees.
	CleanCommand = "agent-clean"
	// ReloadCommand reloads settings and modes.
	ReloadCommand = "agent-reload"
	// BackgroundCommand moves the subagents the main session waits on to the background.
	BackgroundCommand = "agent-bg"
	// AgentFlag selects the initial primary mode.
	AgentFlag = "agent"
	// MentionType identifies hidden mention messages.
	MentionType = "pig-agents-mention"
)

// DefaultMode is the mode name that leaves the primary modes and returns to the session's own configuration.
const DefaultMode = "default"

// Report is what the extension publishes on [AgentsChannel] and truffle-core writes as the live file's "agents"
// object (frontend/internal/agents reads it). Times are Unix milliseconds.
type Report struct {
	// Mode is the active primary mode, [DefaultMode] when the session runs on its own configuration.
	Mode string `json:"mode"`
	// CycleKey is the shortcut that switches to the next primary mode, empty when there is none.
	CycleKey string `json:"cycleKey"`
	// BackgroundKey is the shortcut that moves the subagents the main session waits on to the background.
	BackgroundKey string `json:"backgroundKey,omitempty"`
	// MaxConcurrent is how many runs go at once; more wait in the queue.
	MaxConcurrent int `json:"maxConcurrent"`
	// Modes are the agent definitions that are not disabled, by name.
	Modes []ModeInfo `json:"modes"`
	// Runs are the subagent runs, newest first, at most [MaxListed].
	Runs []RunInfo `json:"runs"`
}

// ModeInfo is one agent definition. Role is "primary", "subagent" or "all"; Source is its file or "built-in:<file>".
type ModeInfo struct {
	Name        string   `json:"name"`
	Description string   `json:"description"`
	Role        string   `json:"role"`
	Model       string   `json:"model,omitempty"`
	Thinking    string   `json:"thinking,omitempty"`
	Tools       []string `json:"tools,omitempty"`
	Denied      []string `json:"denied,omitempty"`
	MaxTurns    int      `json:"maxTurns,omitempty"`
	Source      string   `json:"source"`
	Active      bool     `json:"active,omitempty"`
}

// RunInfo is one subagent run.
type RunInfo struct {
	ID          string `json:"id"`
	Mode        string `json:"mode"`
	Description string `json:"description"`
	Status      string `json:"status"`
	Model       string `json:"model,omitempty"`
	Thinking    string `json:"thinking,omitempty"`
	Started     int64  `json:"started,omitempty"`
	Ended       int64  `json:"ended,omitempty"`
	Tool        string `json:"tool,omitempty"`
	Turns       int    `json:"turns"`
	MaxTurns    int    `json:"maxTurns,omitempty"`
	Tokens      int    `json:"tokens,omitempty"`
	Output      int    `json:"output,omitempty"`
	Background  bool   `json:"background,omitempty"`
	Branch      string `json:"branch,omitempty"`
	Worktree    string `json:"worktree,omitempty"`
	Prompt      string `json:"prompt,omitempty"`
	Error       string `json:"error,omitempty"`
	Report      string `json:"report,omitempty"`
}
