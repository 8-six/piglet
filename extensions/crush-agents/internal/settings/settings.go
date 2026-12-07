// Package settings reads the crush-agents options: the global file the /settings page edits, then the workspace's file,
// whose values win. Permission rules of both are kept, the project's after the global ones.
package settings

import "github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"

const (
	// GlobalFile is the name of the settings file in `<agent dir>/pig-crush/`, which the settings page edits.
	GlobalFile = "agents.json"

	// ProjectFile is the name of the settings file in `<workspace>/.pi/`; its values win over the global file's.
	ProjectFile = "crush-agents.json"
)

// Settings is the merged configuration.
type Settings struct {
	// DefaultMode is the primary mode a session starts in; empty leaves the session as it is.
	DefaultMode string `yaml:"defaultMode"`

	// CycleKey switches to the next primary mode.
	CycleKey string `yaml:"cycleKey"`

	Subagents Subagents `yaml:"subagents"`
	Worktrees Worktrees `yaml:"worktrees"`

	// Permission is read separately to keep the rule order; see Load.
	Permission permission.Policy `yaml:"-"`
}

// Subagents configures the crush_agent tool.
type Subagents struct {
	// MaxConcurrent caps running subagents; more wait in a queue.
	MaxConcurrent int `yaml:"maxConcurrent"`

	// MaxDepth is how many levels of subagents may start their own; 0 means subagents cannot.
	MaxDepth int `yaml:"maxDepth"`

	// DefaultMaxTurns limits turns when the mode sets none; 0 is unlimited.
	DefaultMaxTurns int `yaml:"defaultMaxTurns"`

	// GraceTurns is how many turns past the limit a subagent may take to wrap up before it is stopped.
	GraceTurns int `yaml:"graceTurns"`

	// Background makes runs asynchronous unless the call says otherwise.
	Background *bool `yaml:"background"`

	// KeepFinished is how many finished runs stay in memory, resumable and listed.
	KeepFinished int `yaml:"keepFinished"`
}

// Worktrees configures the crush_agent tool's worktree parameter.
type Worktrees struct {
	// Enabled offers the worktree parameter at all.
	Enabled *bool `yaml:"enabled"`

	// Default is used when the call and the mode do not say.
	Default bool `yaml:"default"`
}

// Defaults returns the built-in settings. There are no default permission rules: everything is allowed until a settings
// file or a mode says otherwise.
func Defaults() Settings {
	background, worktrees := true, true

	return Settings{
		CycleKey: "alt+a",
		Subagents: Subagents{
			MaxConcurrent: defaultMaxConcurrent,
			GraceTurns:    defaultGraceTurns,
			Background:    &background,
			KeepFinished:  defaultKeepFinished,
		},
		Worktrees: Worktrees{Enabled: &worktrees},
	}
}

const (
	defaultMaxConcurrent = 4
	defaultGraceTurns    = 3
	defaultKeepFinished  = 20
)

// WorktreesEnabled reports whether the worktree parameter is offered.
func (s Settings) WorktreesEnabled() bool { return s.Worktrees.Enabled == nil || *s.Worktrees.Enabled }

// BackgroundByDefault reports whether runs are asynchronous when the call does not say.
func (s Settings) BackgroundByDefault() bool {
	return s.Subagents.Background == nil || *s.Subagents.Background
}
