package mode

import (
	"bytes"
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
)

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
	Worktree *bool `yaml:"worktree"`
	// Background is the run_in_background default.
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
		Name:        fm.Name,
		Description: fm.Description,
		Role:        Role(strings.ToLower(fm.Mode)),
		Model:       fm.Model,
		Thinking:    firstNonEmpty(fm.Thinking, fm.Effort),
		MaxTurns:    max(fm.MaxTurns, fm.MaxTurnsCamel),
		PromptMode:  PromptMode(strings.ToLower(fm.PromptMode)),
		Prompt:      strings.TrimSpace(string(body)),
		Worktree:    fm.Worktree,
		Background:  fm.Background,
		Disabled:    fm.Disable || (fm.Enabled != nil && !*fm.Enabled),
		Source:      path,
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

// toolList reads `tools`: "all", "none", "a, b", a list, or a map of name to bool (opencode). It returns the allowlist
// (nil for all) and, for a map, the names set to false.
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
