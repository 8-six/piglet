package permission

import (
	"github.com/8-six/truffle/extensions/pig-durable/internal/glob"
)

// ToolListPolicy preserves action-specific legacy tool entries in a mode's tool lists.
func ToolListPolicy(allow, deny []string) Policy {
	const source = "mode tools"

	var rules []Rule
	if allow != nil {
		rules = append(rules, Rule{Tool: agentToolName, Action: Deny, Source: source})

		for _, name := range allow {
			tool, _ := legacyAction(name)
			if glob.Match(tool, agentToolName, glob.Options{Dot: true, NoCase: true}) {
				rules = append(rules, Rule{Tool: name, Action: Allow, Source: source})
			}
		}
	}

	for _, name := range deny {
		tool, action := legacyAction(name)
		if action != "" && tool == agentToolName {
			rules = append(rules, Rule{Tool: name, Action: Deny, Source: source})
		}
	}

	return Policy{Rules: rules}
}

// ToolListDenyNames keeps legacy action exclusions out of the SDK's whole-tool exclusions.
func ToolListDenyNames(names []string) []string {
	var out []string

	for _, name := range names {
		_, action := legacyAction(name)
		if action == "" {
			out = append(out, name)
		}
	}

	return out
}

// ToolName is name with a legacy tool name replaced by the current one.
func ToolName(name string) string {
	switch name {
	case "agent_result", "agent_spawn", "agent_status", "agent_steer", "agent_stop",
		"crush_agent", "crush_agent_status", "crush_agent_steer", "crush_agent_stop":
		return agentToolName
	}

	return name
}

// ToolNames is names with each legacy tool name replaced by the current one; nil stays nil.
func ToolNames(names []string) []string {
	if names == nil {
		return nil
	}

	out := make([]string, len(names))
	for i, n := range names {
		out[i] = ToolName(n)
	}

	return out
}
