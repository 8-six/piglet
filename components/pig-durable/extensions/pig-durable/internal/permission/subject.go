package permission

import (
	"strings"

	"github.com/8-six/truffle/extensions/pig-durable/internal/glob"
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

// Subject returns the first subject of a call and its kind, for callers that need the raw subject.
func Subject(tool string, input map[string]any) (string, Kind) {
	subjects, kind := callSubjects(tool, input)
	if len(subjects) == 0 {
		return "", kind
	}

	return subjects[0], kind
}

func callSubjects(tool string, input map[string]any) ([]string, Kind) {
	if v := firstString(input, []string{"command", "cmd", "script"}); v != "" && isShellTool(tool) {
		if commands := Commands(v); len(commands) > 0 {
			return commands, KindCommand
		}

		return []string{v}, KindCommand
	}

	if v := firstString(input, []string{"path", "file_path", "filePath", "file", "pattern", "url", "query"}); v != "" {
		return []string{v}, KindPath
	}

	if isShellTool(tool) {
		return []string{""}, KindCommand
	}

	return []string{""}, KindNone
}

func firstString(input map[string]any, keys []string) string {
	for _, k := range keys {
		if s, ok := input[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}

	return ""
}
