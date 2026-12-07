package permission

import (
	"errors"
	"fmt"

	"gopkg.in/yaml.v3"
)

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
		"agent_result": agent, "agent_spawn": agent, "agent_status": agent,
		"agent_steer": agent, "agent_stop": agent, "crush_agent": agent,
		"crush_agent_status": agent, "crush_agent_steer": agent, "crush_agent_stop": agent,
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
