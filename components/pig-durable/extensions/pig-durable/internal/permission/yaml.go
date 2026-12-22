package permission

import (
	"cmp"
	"errors"
	"fmt"
	"slices"

	"gopkg.in/yaml.v3"
)

// FromNode reads the `permission` mapping of a mode file, keeping its order:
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

	// Go through YAML nodes pairwise: each key has one value.
	const pairWidth = 2

	pairs := make([]yamlPair, 0, len(node.Content)/pairWidth)
	for i := 0; i+1 < len(node.Content); i += pairWidth {
		pairs = append(pairs, yamlPair{key: node.Content[i].Value, value: node.Content[i+1]})
	}

	slices.SortStableFunc(pairs, func(a, b yamlPair) int {
		return cmp.Compare(rankDefault(b.key), rankDefault(a.key))
	})

	for _, pair := range pairs {
		rules, err := nodeToolRules(pair.key, pair.value, source)
		if err != nil {
			return Policy{}, err
		}

		policy.Rules = append(policy.Rules, rules...)
	}

	return policy, nil
}

type yamlPair struct {
	key   string
	value *yaml.Node
}

func nodeToolRules(tool string, value *yaml.Node, source string) ([]Rule, error) {
	switch value.Kind { //nolint:exhaustive // All other YAML node kinds use the same error.
	case yaml.ScalarNode:
		action, reason, err := nodeAction(value)
		if err != nil {
			return nil, fmt.Errorf("%s: %s: %w", source, tool, err)
		}

		return []Rule{{Tool: tool, Action: action, Reason: reason, Source: source}}, nil

	case yaml.MappingNode:
		const pairWidth = 2

		var rules []Rule

		for i := 0; i+1 < len(value.Content); i += pairWidth {
			pattern := value.Content[i].Value

			action, reason, err := nodeAction(value.Content[i+1])
			if err != nil {
				return nil, fmt.Errorf("%s: %s %q: %w", source, tool, pattern, err)
			}

			if pattern == "*" || pattern == "**" {
				pattern = ""
			}

			rules = append(rules, Rule{
				Tool: tool, Pattern: pattern, Action: action, Reason: reason, Source: source,
			})
		}

		return rules, nil

	default:
		return nil, fmt.Errorf("%s: %s: %w", source, tool, errPermissionAction)
	}
}

func nodeAction(node *yaml.Node) (Action, string, error) {
	if node.Kind == yaml.ScalarNode {
		action, err := ParseAction(node.Value)

		return action, "", err
	}

	if node.Kind != yaml.MappingNode {
		return "", "", errPermissionAction
	}

	var entry struct {
		Action Action `yaml:"action"`
		Reason string `yaml:"reason"`
	}

	err := node.Decode(&entry)
	if err != nil {
		return "", "", err
	}

	if !slices.Contains([]Action{Allow, Ask, Deny}, entry.Action) {
		return "", "", fmt.Errorf("%w %q", errUnknownAction, entry.Action)
	}

	return entry.Action, entry.Reason, nil
}

var (
	errPermissionMapping = errors.New("permission must be a mapping")
	errPermissionAction  = errors.New("want an action or a mapping of patterns")
)
