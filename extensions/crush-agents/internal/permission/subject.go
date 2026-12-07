package permission

import (
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/glob"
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

// Subject returns what a call's rules match against: a command for shell tools, a path for file tools.
func Subject(tool string, input map[string]any) (string, Kind) {
	if v := firstString(input, []string{"command", "cmd", "script"}); v != "" && isShellTool(tool) {
		return v, KindCommand
	}

	if v := firstString(input, []string{"path", "file_path", "filePath", "file"}); v != "" {
		return v, KindPath
	}

	return "", KindNone
}

func isShellTool(tool string) bool {
	t := strings.ToLower(tool)

	return t == "bash" || t == "shell" || t == "sh" || strings.Contains(t, "bash") ||
		strings.Contains(t, "shell") || strings.HasSuffix(t, "exec")
}

// firstString is the first non-empty string input under keys.
func firstString(input map[string]any, keys []string) string {
	for _, k := range keys {
		if s, ok := input[k].(string); ok && strings.TrimSpace(s) != "" {
			return s
		}
	}

	return ""
}

// options are the glob options for matching a subject of kind k.
func (k Kind) options() glob.Options {
	if k == KindCommand {
		return glob.Command
	}

	return glob.Path
}
