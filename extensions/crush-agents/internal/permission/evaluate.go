package permission

import (
	"slices"
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/glob"
)

// toolNames are matched with dots allowed and without case.

// Decision is the outcome of Evaluate.
type Decision struct {
	Action Action

	// Rule is the rule that decided; nil when none matched and the call is allowed.
	Rule *Rule

	// Subject is the command or path that was matched, if any.
	Subject string
}

// Evaluate returns the action of the last rule that matches the call. With no match the call is allowed.
func (p Policy) Evaluate(tool string, input map[string]any) Decision {
	subject, kind := Subject(tool, input)
	decision := Decision{Action: Allow, Subject: subject}

	for i := range p.Rules {
		rule := &p.Rules[i]

		if !matchesTool(rule.Tool, tool, input) {
			continue
		}

		if rule.Pattern != "" && (subject == "" || !matchSubject(rule.Pattern, subject, kind)) {
			continue
		}

		decision.Action, decision.Rule = rule.Action, rule
	}

	for _, parent := range p.Parents {
		d := parent.Evaluate(tool, input)
		if d.Action.Unattended() == Deny && decision.Action.Unattended() != Deny {
			decision = d
		}
	}

	return decision
}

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

	return (action == "" || action == callAction) && glob.Match(ruleTool, callTool, glob.Options{Dot: true, NoCase: true})
}

// matchSubject matches a command as a whole and each of its `&&`, `||`, `;` or newline parts, so `git push -f` is
// caught inside `cd x && git push -f`.
func matchSubject(pattern, subject string, kind Kind) bool {
	compiled := glob.Compile(pattern, kind.options())

	if compiled.Match(strings.TrimSpace(subject)) {
		return true
	}

	if kind != KindCommand {
		return false
	}

	return slices.ContainsFunc(splitCommand(subject), compiled.Match)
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
