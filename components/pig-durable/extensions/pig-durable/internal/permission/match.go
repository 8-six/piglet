package permission

import (
	"os"
	"slices"
	"strings"

	"github.com/8-six/piglin/extensions/pig-durable/internal/glob"
)

const agentToolName = "agent"

func matchesTool(rule, tool string, input map[string]any) bool {
	ruleTool, action := legacyAction(rule)

	callTool, callAction := legacyAction(tool)
	if callAction == "" && callTool == agentToolName {
		if value, ok := input["action"].(string); ok {
			callAction = value
		}

		if callAction == "" {
			callAction = "run"
		}
	}

	return (action == "" || action == callAction) &&
		glob.Match(ruleTool, callTool, glob.Options{Dot: true, NoCase: true})
}

// matchSubject matches a glob. A trailing " *" also matches the bare command; ~ and $HOME are the home directory.
func matchSubject(pattern, subject string, kind Kind) bool {
	pattern = home(pattern)
	if kind == KindPath {
		pattern = strings.TrimPrefix(pattern, "./")
	}

	subject = strings.TrimSpace(subject)

	if kind == KindCommand && strings.HasSuffix(pattern, " *") && subject == strings.TrimSuffix(pattern, " *") {
		return true
	}

	opt := kind.options()
	if glob.Compile(pattern, opt).Match(subject) {
		return true
	}

	if kind != KindCommand {
		return false
	}

	return slices.ContainsFunc(splitCommand(subject), func(part string) bool {
		return glob.Compile(pattern, opt).Match(strings.TrimSpace(part))
	})
}

// splitCommand splits a shell command at &&, || and ; into its trimmed parts.
func splitCommand(cmd string) []string {
	replacer := strings.NewReplacer("&&", "\n", "||", "\n", ";", "\n")

	var parts []string

	for p := range strings.SplitSeq(replacer.Replace(cmd), "\n") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}

	return parts
}

func home(pattern string) string {
	dir, err := os.UserHomeDir()
	if err != nil || dir == "" {
		return pattern
	}

	switch {
	case pattern == "~" || strings.HasPrefix(pattern, "~/"):
		return dir + pattern[1:]
	case strings.HasPrefix(pattern, "$HOME"):
		return dir + strings.TrimPrefix(pattern, "$HOME")
	default:
		return pattern
	}
}

// legacyAction maps an old agent tool name to its current tool and action.
func legacyAction(name string) (tool, action string) {
	switch name {
	case "crush_agent", "agent_spawn":
		return agentToolName, "run"
	case "crush_agent_status", "agent_status", "agent_result":
		return agentToolName, "status"
	case "crush_agent_steer", "agent_steer":
		return agentToolName, "steer"
	case "crush_agent_stop", "agent_stop":
		return agentToolName, "stop"
	default:
		return name, ""
	}
}
