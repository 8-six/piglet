package permission

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/8-six/piglin/extensions/pig-durable/internal/glob"
)

// Kind is how a tool's subject is matched.
type Kind int

const (
	// KindNone means the tool has no subject; only rules without a pattern apply.
	KindNone Kind = iota
	// KindCommand matches a shell command with [glob.Command].
	KindCommand
	// KindPath matches a file path with [glob.Path].
	KindPath
)

// options are the glob options for matching a subject of kind k.
func (k Kind) options() glob.Options {
	if k == KindCommand {
		return glob.Command
	}

	return glob.Path
}

// call is a tool call as the rules see it.
type call struct {
	tool     string
	input    map[string]any
	kind     Kind
	line     string
	subjects []subject
	writes   []string // files a command line redirects output to
}

// subject is one part of a call: its text, and the forms a rule pattern is matched against.
type subject struct {
	text  string
	forms []string
}

func (s subject) matches(pattern string, kind Kind) bool {
	return slices.ContainsFunc(s.forms, func(form string) bool { return matchSubject(pattern, form, kind) })
}

func newCall(cwd, tool string, input map[string]any) call {
	c := call{tool: tool, input: input, kind: KindNone}

	if v := firstString(input, []string{"command", "cmd", "script"}); v != "" && isShellTool(tool) {
		commands, writes := parseLine(v)
		if len(commands) == 0 {
			commands = []string{v}
		}

		c.kind, c.line, c.writes = KindCommand, v, writes
		for _, command := range commands {
			c.subjects = append(c.subjects, subject{text: command, forms: []string{command}})
		}

		return c
	}

	if v := firstString(input, []string{"path", "file_path", "filePath", "file"}); v != "" {
		c.kind, c.line = KindPath, v
		c.subjects = []subject{{text: v, forms: pathForms(cwd, v)}}

		return c
	}

	if v := firstString(input, []string{"pattern", "url", "query"}); v != "" {
		c.kind, c.line = KindPath, v
		c.subjects = []subject{{text: v, forms: []string{v}}}

		return c
	}

	if isShellTool(tool) {
		c.kind = KindCommand
	}

	c.subjects = []subject{{forms: []string{""}}}

	return c
}

// pathForms are the canonical spellings of path: absolute, and relative to cwd when inside it. The written form is not
// one of them, or "src/../x" would match "src/**". Symlinks are not resolved.
func pathForms(cwd, path string) []string {
	abs := home(path)

	if cwd == "" {
		cwd, _ = os.Getwd() // "" leaves a relative path relative
	}

	if !filepath.IsAbs(abs) {
		abs = filepath.Join(cwd, abs)
	}

	abs = filepath.Clean(abs)
	forms := []string{filepath.ToSlash(abs)}

	rel, err := filepath.Rel(cwd, abs)
	if err == nil && filepath.IsAbs(abs) && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		forms = append(forms, filepath.ToSlash(rel))
	} else if !filepath.IsAbs(abs) {
		forms[0] = filepath.ToSlash(abs)
	}

	return forms
}

func firstString(input map[string]any, keys []string) string {
	for _, k := range keys {
		if s, ok := input[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}

	return ""
}
