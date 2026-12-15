// The types of everything crush-agents publishes: the report event, the live-file "agents" object and the settings
// page. docs/ref/agents.md describes them.

package crushagents

import (
	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
)

// Channels on the event bus. The crush extension relays the report and the pages into the live file.
const (
	// AgentsChannel carries the current agents report.
	AgentsChannel = "pig-crush:agents"
	// AgentsRequest asks the extension to publish its report again.
	AgentsRequest = "pig-crush:agents:request" // asks for the report again
	// SettingsChannel carries the settings page, [settingspage.Channel].
	SettingsChannel = settingspage.Channel
	// SettingsRequest asks for the pages again, [settingspage.Request].
	SettingsRequest = settingspage.Request
)

// Names of what crush-agents puts into PiG: the commands, the tools, the flag and the custom messages.
const (
	// SwitchCommand selects a primary mode.
	SwitchCommand = "agent"
	// StopCommand stops a subagent run.
	StopCommand = "agent-stop"
	// CleanCommand removes finished runs’ worktrees.
	CleanCommand = "agent-clean"
	// ReloadCommand reloads settings and modes.
	ReloadCommand = "agent-reload"
	// AgentFlag selects the initial primary mode.
	AgentFlag = "agent"
	// ReportType identifies subagent report messages.
	ReportType = "crush-agents"
	// MentionType identifies hidden mention messages.
	MentionType = "crush-agents-mention"
)

// DefaultMode is the mode name that leaves the primary modes and returns to the session's own configuration.
const DefaultMode = "default"

// Report is what the extension publishes on [AgentsChannel] and the crush extension writes as the live file's "agents"
// object (frontend/internal/agents reads it). Times are Unix milliseconds.
type Report struct {
	// Mode is the active primary mode, [DefaultMode] when the session runs on its own configuration.
	Mode string `json:"mode"`
	// CycleKey is the shortcut that switches to the next primary mode, empty when there is none.
	CycleKey string `json:"cycleKey"`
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

// RunInfo is one subagent run. Status is "queued", "running", "done", "failed" or "stopped". Tokens is the size of the
// run's context after its latest reply and Output the tokens it wrote in all its replies. Report is the run's final
// reply, cut to [ReportRunes].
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

// Tab is the settings page's schema, [settingspage.Tab].
type Tab = settingspage.Tab

// TabGroup is a titled group of settings, [settingspage.Group].
type TabGroup = settingspage.Group

// TabField is one setting, [settingspage.Field].
type TabField = settingspage.Field
