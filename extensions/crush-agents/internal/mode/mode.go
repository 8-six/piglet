// Package mode loads modes: Markdown files with YAML frontmatter in an `agents/` directory, as opencode and tintinweb's
// pi-subagents use them. The frontmatter configures the mode; the body is its system prompt. A mode can drive the main
// session (primary), run as a subagent, or both.
package mode

import (
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
)

// Role says where a mode can be used. It is the frontmatter's `mode` key.
type Role string

const (
	// RolePrimary modes can drive the main session.
	RolePrimary Role = "primary"

	// RoleSubagent modes can be started with the crush_agent tool.
	RoleSubagent Role = "subagent"

	// RoleAll modes can be both.
	RoleAll Role = "all"
)

// PromptMode says how the body combines with the session's system prompt.
type PromptMode string

const (
	// PromptAppend adds the mode's prompt after the session's.
	PromptAppend PromptMode = "append"
	// PromptReplace uses the mode's prompt instead of the session's.
	PromptReplace PromptMode = "replace"
)

// Mode is one definition.
type Mode struct {
	// Name is the mode's name, unique case-insensitively.
	Name        string
	Description string
	// Role is primary, subagent or all.
	Role Role

	// Model is "provider/id" or a bare id; empty inherits.
	Model string

	// Thinking is a thinking level (off, minimal, low, medium, high, xhigh); empty inherits.
	Thinking string

	// Tools lists allowed tools as globs; nil allows all. DisallowedTools are removed after it.
	Tools []string
	// DisallowedTools are tool globs removed after Tools.
	DisallowedTools []string

	// ToolPolicy preserves action-specific legacy tool list restrictions.
	ToolPolicy permission.Policy

	// Permission are the mode's permission rules, applied after the settings'.
	Permission permission.Policy
	// MaxTurns bounds a subagent's turns; 0 is the settings' limit.
	MaxTurns int
	// PromptMode says how Prompt combines with the session's prompt.
	PromptMode PromptMode
	// Prompt is the file's body.
	Prompt string

	// Worktree and Background are the mode's defaults for the crush_agent tool's parameters; nil defers to the
	// settings.
	Worktree *bool
	// Background is the run_in_background default.
	Background *bool

	// Disabled hides a mode, including a built-in one of the same name.
	Disabled bool

	// Source is the file path, or "built-in:<file>".
	Source string
}

// Primary reports whether the mode can drive the main session.
func (m Mode) Primary() bool { return m.Role == RolePrimary || m.Role == RoleAll }

// Subagent reports whether the crush_agent tool can start it.
func (m Mode) Subagent() bool { return m.Role == RoleSubagent || m.Role == RoleAll || m.Role == "" }

// Key is the case-insensitive lookup name.
func Key(name string) string { return strings.ToLower(strings.TrimSpace(name)) }
