// Package mode loads modes: Markdown files with YAML frontmatter in an `agents/` directory, as opencode and tintinweb's
// pi-subagents use them.
package mode

import (
	"bytes"
	"cmp"
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
)

// Builtins parses the embedded modes. They are part of the binary, so a parse error is a bug.
func Builtins() []Mode {
	entries, err := fs.ReadDir(builtinFiles, "builtin")
	if err != nil {
		panic(err)
	}

	modes := make([]Mode, 0, len(entries))

	for _, entry := range entries {
		data, err := builtinFiles.ReadFile("builtin/" + entry.Name())
		if err != nil {
			panic(err)
		}

		m, err := Parse("built-in:"+entry.Name(), data)
		if err != nil {
			panic(fmt.Sprintf("crush-agents: built-in mode %s: %v", entry.Name(), err))
		}

		modes = append(modes, m)
	}

	return modes
}

// builtinFiles are the modes that exist without any user file, in `.mode` files (the format of the `.md` modes, named
// so that Markdown tools leave the frontmatter alone). A user file of the same name replaces one.
//
//go:embed builtin/*.mode
var builtinFiles embed.FS

// Dirs returns the mode directories in load order: global, then project. Later ones win.
func Dirs(agentDir, cwd string) []string {
	var dirs []string

	if agentDir != "" {
		dirs = append(dirs, filepath.Join(agentDir, "agents"))
	}

	if cwd != "" {
		dirs = append(dirs, filepath.Join(cwd, ".agents", "agents"), filepath.Join(cwd, ".pi", "agents"))
	}

	return dirs
}

// Catalog is the merged set of modes.
type Catalog struct {
	// byKey are the modes by lower-case name.
	byKey map[string]Mode
	// order are the keys in the order the modes were first added.
	order []string
}

// Load reads the built-ins, then every `*.md` in dirs. Broken files are skipped and reported in the error.
func Load(dirs ...string) (*Catalog, error) {
	c := &Catalog{byKey: map[string]Mode{}}

	for _, m := range Builtins() {
		c.put(m)
	}

	var errs []error

	for _, dir := range dirs {
		entries, err := os.ReadDir(dir)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			errs = append(errs, err)

			continue
		}

		for _, entry := range entries {
			err := c.loadEntry(dir, entry)
			if err != nil {
				errs = append(errs, err)
			}
		}
	}

	return c, errors.Join(errs...)
}

// Get returns an enabled mode by name.
func (c *Catalog) Get(name string) (Mode, bool) {
	m, ok := c.byKey[Key(name)]

	return m, ok && !m.Disabled
}

// All returns enabled modes sorted by name.
func (c *Catalog) All() []Mode {
	var out []Mode

	for _, key := range c.order {
		if m := c.byKey[key]; !m.Disabled {
			out = append(out, m)
		}
	}

	slices.SortFunc(out, func(a, b Mode) int { return cmp.Compare(Key(a.Name), Key(b.Name)) })

	return out
}

// Primaries returns the modes that can drive the main session, sorted by name.
func (c *Catalog) Primaries() []Mode { return c.filter(Mode.Primary) }

// Subagents returns the modes the crush_agent tool can start, sorted by name.
func (c *Catalog) Subagents() []Mode { return c.filter(Mode.Subagent) }

// filter is the enabled modes keep accepts, sorted by name.
func (c *Catalog) filter(keep func(Mode) bool) []Mode {
	var out []Mode

	for _, m := range c.All() {
		if keep(m) {
			out = append(out, m)
		}
	}

	return out
}

// put adds m, replacing a mode of the same name in place.
func (c *Catalog) put(m Mode) {
	key := Key(m.Name)
	if _, exists := c.byKey[key]; !exists {
		c.order = append(c.order, key)
	}

	c.byKey[key] = m
}

func (c *Catalog) loadEntry(dir string, entry fs.DirEntry) error {
	if entry.IsDir() || !strings.EqualFold(filepath.Ext(entry.Name()), ".md") {
		return nil
	}

	path := filepath.Join(dir, entry.Name())

	data, err := os.ReadFile(path) //nolint:gosec // mode files are read from the configured directories
	if err != nil {
		return err
	}

	m, err := Parse(path, data)
	if err != nil {
		return err
	}

	c.put(m)

	return nil
}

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

	// Permission are the mode's permission rules, a tightening overlay on the base policy.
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

// frontmatter is the YAML header. Keys accept the spellings of the references where they differ.
type frontmatter struct {
	// Name is the mode's name; empty takes the file name.
	Name        string `yaml:"name"`
	Description string `yaml:"description"`
	// Mode is the role: primary, subagent or all.
	Mode string `yaml:"mode"`

	Model    string `yaml:"model"`
	Thinking string `yaml:"thinking"`
	// Effort is Thinking's other spelling.
	Effort string `yaml:"effort"`

	// Tools are allowed tool globs: a list, a comma-separated string, or a map of name to false.
	Tools           yaml.Node `yaml:"tools"`
	DisallowedTools yaml.Node `yaml:"disallowed_tools"` //nolint:tagliatelle // compatible with existing mode files
	// DenyTools is DisallowedTools' other spelling.
	DenyTools  yaml.Node `yaml:"deny-tools"` //nolint:tagliatelle // compatible with existing mode files
	Permission yaml.Node `yaml:"permission"`

	// MaxTurns bounds a subagent's turns.
	MaxTurns int `yaml:"max_turns"` //nolint:tagliatelle // compatible with existing mode files
	// MaxTurnsCamel is MaxTurns' other spelling.
	MaxTurnsCamel int `yaml:"maxTurns"`
	// PromptMode is append or replace.
	PromptMode string `yaml:"prompt_mode"` //nolint:tagliatelle // compatible with existing mode files

	// Worktree is the worktree default.
	Worktree   *bool `yaml:"worktree"`
	Background *bool `yaml:"run_in_background"` //nolint:tagliatelle // compatible with existing mode files
	// Enabled false hides the mode.
	Enabled *bool `yaml:"enabled"`
	// Disable true hides the mode.
	Disable bool `yaml:"disable"`
}

// Parse reads one mode file. The name defaults to the file name without its extension.
func Parse(path string, data []byte) (Mode, error) {
	header, body := split(data)

	var fm frontmatter

	if len(header) > 0 {
		err := yaml.Unmarshal(header, &fm)
		if err != nil {
			return Mode{}, fmt.Errorf("%s: frontmatter: %w", path, err)
		}
	}

	m := Mode{
		Name: fm.Name, Description: fm.Description, Role: Role(strings.ToLower(fm.Mode)), Model: fm.Model,
		Thinking: firstNonEmpty(fm.Thinking, fm.Effort), MaxTurns: max(fm.MaxTurns, fm.MaxTurnsCamel),
		PromptMode: PromptMode(strings.ToLower(fm.PromptMode)), Prompt: strings.TrimSpace(string(body)),
		Worktree: fm.Worktree, Background: fm.Background, Disabled: fm.Disable || (fm.Enabled != nil && !*fm.Enabled),
		Source: path,
	}
	if m.Name == "" {
		m.Name = strings.TrimSuffix(filepath.Base(path), filepath.Ext(path))
	}

	err := validateMode(&m, fm, path)
	if err != nil {
		return Mode{}, err
	}

	tools, disabled := toolList(&fm.Tools)
	m.Tools = tools
	more, _ := toolList(&fm.DisallowedTools)
	deny, _ := toolList(&fm.DenyTools)
	m.DisallowedTools = append(append(disabled, more...), deny...)
	m.ToolPolicy = permission.ToolListPolicy(m.Tools, m.DisallowedTools)
	m.Tools = permission.ToolNames(m.Tools)
	m.DisallowedTools = permission.ToolListDenyNames(m.DisallowedTools)

	policy, err := permission.FromNode(&fm.Permission, path)
	if err != nil {
		return Mode{}, err
	}

	m.Permission = policy

	return m, nil
}

// split separates `---` frontmatter from the body.
func split(data []byte) (header, body []byte) {
	data = bytes.TrimPrefix(data, []byte("\xef\xbb\xbf"))
	normalized := bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))

	if !bytes.HasPrefix(normalized, []byte("---\n")) {
		return nil, normalized
	}

	rest := normalized[4:]

	before, after0, ok := bytes.Cut(rest, []byte("\n---"))
	if !ok {
		return nil, normalized
	}

	after := after0
	if i := bytes.IndexByte(after, '\n'); i >= 0 {
		after = after[i+1:]
	} else {
		after = nil
	}

	return before, after
}

// toolList reads `tools`: "all", "none", "a, b", a list, or a map of name to bool (opencode).
func toolList(node *yaml.Node) (allowed, disabled []string) {
	switch node.Kind {
	case yaml.ScalarNode:
		return scalarTools(node.Value), nil

	case yaml.SequenceNode:
		allowed = []string{}

		for _, item := range node.Content {
			if v := strings.TrimSpace(item.Value); v != "" {
				allowed = append(allowed, v)
			}
		}

		return allowed, nil

	case yaml.MappingNode:
		for i := 0; i+1 < len(node.Content); i += 2 {
			if node.Content[i+1].Value == "false" {
				disabled = append(disabled, node.Content[i].Value)
			}
		}

		return nil, disabled
	case yaml.DocumentNode, yaml.AliasNode:
		fallthrough
	default:
		return nil, nil
	}
}

func scalarTools(value string) []string {
	v := strings.TrimSpace(value)
	switch strings.ToLower(v) {
	case "", "all", "*":
		return nil
	case "none":
		return []string{}
	default:
		var allowed []string

		for part := range strings.SplitSeq(v, ",") {
			if part = strings.TrimSpace(part); part != "" {
				allowed = append(allowed, part)
			}
		}

		return allowed
	}
}

// firstNonEmpty is the first non-empty value.
func firstNonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}

	return ""
}

var (
	errInvalidRole       = errors.New("want primary, subagent or all")
	errInvalidPromptMode = errors.New("want append or replace")
)

func validateMode(m *Mode, fm frontmatter, path string) error {
	switch m.Role {
	case "":
		m.Role = RoleSubagent
	case RolePrimary, RoleSubagent, RoleAll:
	default:
		return fmt.Errorf("%s: mode %q: %w", path, fm.Mode, errInvalidRole)
	}

	switch m.PromptMode {
	case "":
		m.PromptMode = PromptAppend
	case PromptAppend, PromptReplace:
	default:
		return fmt.Errorf("%s: prompt_mode %q: %w", path, fm.PromptMode, errInvalidPromptMode)
	}

	return nil
}
