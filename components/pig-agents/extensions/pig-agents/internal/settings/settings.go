// Package settings reads the pig-agents options: the global file the /settings page edits, then the workspace's file,
// whose values win.
package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// GlobalPath is the global file under agentDir, the file the /settings page edits.
func GlobalPath(agentDir string) string { return filepath.Join(agentDir, "pig-agents", GlobalFile) }

// Paths returns the global and project settings paths.
func Paths(agentDir, cwd string) []string {
	var paths []string

	if agentDir != "" {
		paths = append(paths, GlobalPath(agentDir))
	}

	if cwd != "" {
		paths = append(paths, ProjectPath(cwd))
	}

	return paths
}

// Load merges the defaults with each existing file in order.
func Load(paths ...string) (Settings, error) {
	s := Defaults()

	var errs []error

	for _, path := range paths {
		data, err := os.ReadFile(path) //nolint:gosec // callers select the settings files to merge
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			errs = append(errs, err)

			continue
		}

		err = merge(&s, data, path)
		if err != nil {
			errs = append(errs, err)
		}
	}

	return s, errors.Join(errs...)
}

// merge applies one file. JSON is YAML, so one parser reads both; keys the file omits keep their earlier value.
func merge(s *Settings, data []byte, source string) error {
	err := yaml.Unmarshal(data, s)
	if err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}

	return nil
}

// ProjectPath is the settings file of the workspace at cwd, whose values win over the global file's.
func ProjectPath(cwd string) string { return filepath.Join(cwd, ".pi", ProjectFile) }

const (
	// GlobalFile is the name of the settings file in `<agent dir>/pig-agents/`, which the settings page edits.
	GlobalFile = "agents.json"

	// ProjectFile is the name of the settings file in `<workspace>/.pi/`; its values win over the global file's.
	ProjectFile = "pig-agents.json"
)

// Settings is the merged configuration.
type Settings struct {
	// DefaultMode is the primary mode a session starts in; empty leaves the session as it is.
	DefaultMode string `yaml:"defaultMode"`

	// CycleKey switches to the next primary mode.
	CycleKey string `yaml:"cycleKey"`

	// BackgroundKey moves the subagents the main session waits on to the background.
	BackgroundKey string `yaml:"backgroundKey"`

	Subagents Subagents `yaml:"subagents"`
	Worktrees Worktrees `yaml:"worktrees"`
}

// Subagents configures the agent tool.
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

// Worktrees configures the agent tool's worktree parameter.
type Worktrees struct {
	// Enabled offers the worktree parameter at all.
	Enabled *bool `yaml:"enabled"`

	// Default is used when the call and the mode do not say.
	Default bool `yaml:"default"`
}

// Defaults returns the built-in settings.
func Defaults() Settings {
	background, worktrees := true, true

	return Settings{
		CycleKey: "alt+a", BackgroundKey: "ctrl+b",
		Subagents: Subagents{
			MaxConcurrent: defaultMaxConcurrent, GraceTurns: defaultGraceTurns, Background: &background,
			KeepFinished: defaultKeepFinished,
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
