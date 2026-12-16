// Package permission decides whether a tool call may run: allow, ask or deny, from ordered rules keyed by tool name
// and, for shell and file tools, by a glob over the command or path. The last matching rule wins.
package permission

import (
	"errors"
	"fmt"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/glob"
)

// Action is a rule's verdict.
type Action string

const (
	// Allow runs the call.
	Allow Action = "allow"
	// Ask asks the user; with nobody to ask it denies.
	Ask Action = "ask"
	// Deny blocks the call.
	Deny Action = "deny"
)

// ParseAction reads an action name.
func ParseAction(s string) (Action, error) {
	switch Action(s) {
	case Allow, Ask, Deny:
		return Action(s), nil
	}

	return "", fmt.Errorf("%w %q (want allow, ask or deny)", errUnknownAction, s)
}

var errUnknownAction = errors.New("unknown permission action")

// Unattended is the action to apply where no one can answer: ask becomes deny.
func (a Action) Unattended() Action {
	if a == Ask {
		return Deny
	}

	return a
}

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

// The choices of the permission prompt, in its order.
const (
	// AllowOnce lets the one pending call run.
	AllowOnce = "Allow"

	// AllowSession lets the call run and remembers the answer for the rest of the session.
	AllowSession = "Allow for this session"

	// DenyCall stops the pending call and tells the model it was refused.
	DenyCall = "Deny"
)

// Choices are the permission prompt's options.
var Choices = []string{AllowOnce, AllowSession, DenyCall} //nolint:gochecknoglobals

// Title is the permission prompt's one-line title: "Allow bash?
func Title(tool, subject, rule string) string {
	return fmt.Sprintf("Allow %s? %s (rule %s)", tool, subject, rule)
}

// Grant is what a session remembers after "Allow for this session": the rule that asked, so a later call it matches is
// allowed without asking. A call that matched no rule never asks, so it has no grant.
func Grant(d Decision) string {
	if d.Rule == nil {
		return ""
	}

	return d.Rule.Tool + "\x00" + d.Rule.Pattern + "\x00" + d.Rule.Source
}

// Rule is one entry. Tool is a glob over tool names; Pattern, when set, a glob over the call's subject.
type Rule struct {
	// Tool is a tool name glob.
	Tool string `json:"tool"`
	// Pattern is a glob over the call's subject (command or path); empty matches any.
	Pattern string `json:"pattern,omitempty"`
	Action  Action `json:"action"`

	// Source names where the rule came from, for messages.
	Source string `json:"source,omitempty"`
}

// Policy is an ordered rule list; later rules override earlier ones. The empty policy allows everything.
type Policy struct {
	// Rules are evaluated in order; the last match wins.
	Rules   []Rule   `json:"rules"`
	Parents []Policy `json:"parents,omitempty"`
}

// Then returns a policy with other's rules after p's, so they take precedence.
func (p Policy) Then(other Policy) Policy {
	rules := make([]Rule, 0, len(p.Rules)+len(other.Rules))
	rules = append(rules, p.Rules...)
	rules = append(rules, other.Rules...)

	return Policy{Rules: rules}
}

// Intersect restricts a policy by another policy, without allowing later rules to override either.
func (p Policy) Intersect(other Policy) Policy {
	return Policy{Parents: []Policy{p, other}}
}

// FromNode reads the `permission` mapping of a settings file or mode frontmatter, keeping its order:
//
//	permission:
//	  "*": allow
//	  edit: ask
//	  bash:
//	    "*": allow
//	    "git push*": ask
func FromNode(node *yaml.Node, source string) (Policy, error) {
	var policy Policy

	if node == nil || node.Kind == 0 {
		return policy, nil
	}

	if node.Kind == yaml.DocumentNode && len(node.Content) > 0 {
		node = node.Content[0]
	}

	// `permission: deny` applies to every tool.
	if node.Kind == yaml.ScalarNode {
		action, err := ParseAction(node.Value)
		if err != nil {
			return policy, fmt.Errorf("%s: %w", source, err)
		}

		return Policy{Rules: []Rule{{Tool: "*", Action: action, Source: source}}}, nil
	}

	if node.Kind != yaml.MappingNode {
		return policy, fmt.Errorf("%s: %w", source, errPermissionMapping)
	}

	return readRules(policy, node, source)
}

func readRules(policy Policy, node *yaml.Node, source string) (Policy, error) {
	for i := 0; i+1 < len(node.Content); i += 2 {
		tool, value := node.Content[i].Value, node.Content[i+1]

		switch value.Kind { //nolint:exhaustive // All other YAML node kinds use the same error.
		case yaml.ScalarNode:
			action, err := ParseAction(value.Value)
			if err != nil {
				return policy, fmt.Errorf("%s: %s: %w", source, tool, err)
			}

			policy.Rules = append(policy.Rules, Rule{Tool: tool, Action: action, Source: source})

		case yaml.MappingNode:
			var err error

			policy, err = readPatterns(policy, value, source, tool)
			if err != nil {
				return policy, err
			}

		default:
			return policy, fmt.Errorf("%s: %s: %w", source, tool, errPermissionAction)
		}
	}

	return policy, nil
}

func readPatterns(policy Policy, value *yaml.Node, source, tool string) (Policy, error) {
	for j := 0; j+1 < len(value.Content); j += 2 {
		pattern := value.Content[j].Value

		action, err := ParseAction(value.Content[j+1].Value)
		if err != nil {
			return policy, fmt.Errorf("%s: %s %q: %w", source, tool, pattern, err)
		}

		if pattern == "*" || pattern == "**" {
			pattern = ""
		}

		policy.Rules = append(policy.Rules, Rule{Tool: tool, Pattern: pattern, Action: action, Source: source})
	}

	return policy, nil
}

var (
	errPermissionMapping = errors.New("permission must be a mapping")
	errPermissionAction  = errors.New("want an action or a mapping of patterns")
)

// legacyTools returns names still found in older settings and mode files.
func legacyTools() map[string]string {
	const agent = "agent"

	return map[string]string{
		"agent_result": agent, "agent_spawn": agent, "agent_status": agent, "agent_steer": agent, "agent_stop": agent,
		"crush_agent": agent, "crush_agent_status": agent, "crush_agent_steer": agent, "crush_agent_stop": agent,
	}
}

// ToolName is name with a legacy tool name replaced by the current one.
func ToolName(name string) string {
	if current, ok := legacyTools()[name]; ok {
		return current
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
