package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
)

// Settings files: the global one, <agentDir>/pig-crush/prune.json, which the /settings page edits, and the project one,
// <workspace>/.pi/crush-cache-aware-prune.json, whose keys win. A workspace that still has the file of the extension's
// old name, crush-prune.json, keeps it until it makes the new one.
const (
	globalFile     = "prune.json"
	projectFile    = "crush-cache-aware-prune.json"
	oldProjectFile = "crush-prune.json"

	// MinCap is the smallest cap: the smallest compaction trigger Anthropic's server-side compaction accepts.
	MinCap = 50_000

	defaultErrorTurns = 4
	defaultMinTokens  = 200
	defaultHorizon    = 10
	defaultMargin     = 2
	defaultCap        = 350_000
)

// Settings is the merged configuration. Decoding a file into Defaults() overwrites only the keys it sets.
type Settings struct {
	Enabled    bool       `json:"enabled"`
	Strategies strategies `json:"strategies"`
	Protect    protect    `json:"protect"`
	Gate       gate       `json:"gate"`
	ContextCap contextCap `json:"contextCap"`
	Compress   compress   `json:"compress"`
}

type strategies struct {
	Dedupe        bool     `json:"dedupe"`
	DedupeTools   []string `json:"dedupeTools"`
	Superseded    bool     `json:"superseded"`
	Errors        bool     `json:"errors"`
	ErrorMinTurns int      `json:"errorMinTurns"` // user turns a failure must be old
}

type protect struct {
	RecentTurns int      `json:"recentTurns"`
	Tools       []string `json:"tools"` // added to protectedTools, not replacing them
	Paths       []string `json:"paths"` // globs of files whose reads are never pruned
	MinTokens   int      `json:"minTokens"`
}

type gate struct {
	Horizon    int     `json:"horizon"`
	Margin     float64 `json:"margin"`
	WarmPrunes bool    `json:"warmPrunes"`
}

type contextCap struct {
	Enabled   bool `json:"enabled"`
	MaxTokens int  `json:"maxTokens"`
}

type compress struct {
	Enabled bool `json:"enabled"` // registers the tool; takes effect at the next session
}

// protectedTools are never pruned: their results carry state the model acts on (plans, to-dos, subagent reports,
// answers, notes) or are the edit history itself.
//
//nolint:gochecknoglobals // read-only list
var protectedTools = []string{
	"agent_spawn", "agent_status", CompressTool, "ask", "edit", "memory_edit", "skill", "todo", "write",
}

// Defaults is the built-in configuration.
func Defaults() Settings {
	return Settings{
		Enabled: true,
		Strategies: strategies{
			Dedupe: true, DedupeTools: []string{"find", "grep", "ls", "read"}, Superseded: true, Errors: true,
			ErrorMinTurns: defaultErrorTurns,
		},
		Protect: protect{
			RecentTurns: defaultErrorTurns, Tools: []string{}, Paths: []string{}, MinTokens: defaultMinTokens,
		},
		Gate:       gate{Horizon: defaultHorizon, Margin: defaultMargin, WarmPrunes: true},
		ContextCap: contextCap{Enabled: true, MaxTokens: defaultCap},
	}
}

// fix replaces values that cannot work with the defaults.
func (s *Settings) fix() {
	d := Defaults()

	if s.Strategies.ErrorMinTurns < 1 {
		s.Strategies.ErrorMinTurns = d.Strategies.ErrorMinTurns
	}

	if s.Protect.RecentTurns < 0 {
		s.Protect.RecentTurns = d.Protect.RecentTurns
	}

	if s.Gate.Horizon < 1 {
		s.Gate.Horizon = d.Gate.Horizon
	}

	if s.Gate.Margin < 1 {
		s.Gate.Margin = d.Gate.Margin
	}

	if s.ContextCap.MaxTokens < MinCap {
		s.ContextCap.MaxTokens = d.ContextCap.MaxTokens
	}
}

func (s *Settings) protectedTools() map[string]bool {
	tools := map[string]bool{}

	for _, name := range slices.Concat(protectedTools, s.Protect.Tools) {
		tools[name] = true
	}

	return tools
}

// load merges the defaults with each existing file in order. A missing file is skipped; a broken one is an error naming
// it, and the settings read so far are still returned.
func load(paths ...string) (Settings, error) {
	s := Defaults()

	var errs []error

	for _, path := range paths {
		data, err := os.ReadFile(path) //nolint:gosec // the extension's own settings files
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			errs = append(errs, fmt.Errorf("read %s: %w", path, err))

			continue
		}

		err = json.Unmarshal(data, &s)
		if err != nil {
			errs = append(errs, fmt.Errorf("decode %s: %w", path, err))
		}
	}

	s.fix()

	return s, errors.Join(errs...)
}

// GlobalPath is the global settings file the /settings page edits.
func GlobalPath(agentDir string) string { return filepath.Join(agentDir, "pig-crush", globalFile) }

// ProjectPath is the project settings file of the workspace at cwd, whose keys win over the global file's.
func ProjectPath(cwd string) string {
	path := filepath.Join(cwd, ".pi", projectFile)
	if fileExists(path) {
		return path
	}

	if old := filepath.Join(cwd, ".pi", oldProjectFile); fileExists(old) {
		return old
	}

	return path
}

func fileExists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}

// settingsPaths are the files in reading order; an empty directory is left out.
func settingsPaths(agentDir, cwd string) []string {
	var paths []string

	if agentDir != "" {
		paths = append(paths, GlobalPath(agentDir))
	}

	if cwd != "" {
		paths = append(paths, ProjectPath(cwd))
	}

	return paths
}

// source reads the settings files and rereads them when one changed, so a change made in /settings applies to the next
// request.
type source struct {
	mu    sync.Mutex // guards every field
	paths []string
	stamp string
	cur   Settings
	err   error
}

// stampOf identifies the files' state: each path with its modification time and size.
func stampOf(paths []string) string {
	var stamp strings.Builder

	for _, p := range paths {
		info, err := os.Stat(p)
		if err == nil {
			fmt.Fprintf(&stamp, "%s|%d|%d;", p, info.ModTime().UnixNano(), info.Size())
		}
	}

	return stamp.String()
}

// use points the source at paths and reads them now.
func (r *source) use(paths []string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.paths, r.stamp = paths, ""
	r.refresh()
}

// get is the current settings, read again when a file changed.
func (r *source) get() Settings {
	r.mu.Lock()
	defer r.mu.Unlock()

	if r.paths != nil && stampOf(r.paths) != r.stamp {
		r.refresh()
	}

	if r.cur.Strategies.DedupeTools == nil {
		r.cur = Defaults()
	}

	return r.cur
}

func (r *source) refresh() {
	r.stamp = stampOf(r.paths)
	r.cur, r.err = load(r.paths...)
}

func (r *source) failure() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.err
}

// CompressTool is the optional tool that replaces earlier outputs with the model's summary.
const CompressTool = "crush_compress"
