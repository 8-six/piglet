package permission

import (
	"bytes"
	"cmp"
	"encoding/json"
	"fmt"
	"slices"
)

// parseRules reads the permission map of permissions.json in file order: a tool's value is an action, or a map of
// subject patterns to an action or {"action", "reason"}. The top-level "*" is sorted before other tools, so any other
// rule overrides it wherever the file puts it.
func parseRules(raw json.RawMessage) ([]Rule, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}

	tools, err := ordered(raw)
	if err != nil {
		return nil, err
	}

	slices.SortStableFunc(tools, func(a, b pair) int {
		return cmp.Compare(rankDefault(b.key), rankDefault(a.key))
	})

	var rules []Rule

	for _, tool := range tools {
		more, err := toolRules(tool)
		if err != nil {
			return nil, err
		}

		rules = append(rules, more...)
	}

	return rules, nil
}

// toolRules reads one tool's value: an action, or its patterns in file order, where "*" is the tool's default.
func toolRules(tool pair) ([]Rule, error) {
	if tool.value[0] != '{' || isAction(tool.value) {
		r, err := rule(tool.key, "", tool.value)

		return []Rule{r}, err
	}

	patterns, err := ordered(tool.value)
	if err != nil {
		return nil, err
	}

	rules := make([]Rule, 0, len(patterns))

	for _, p := range patterns {
		pattern := p.key
		if pattern == "*" || pattern == "**" {
			pattern = ""
		}

		r, err := rule(tool.key, pattern, p.value)
		if err != nil {
			return nil, err
		}

		rules = append(rules, r)
	}

	return rules, nil
}

// isAction reports whether an object is one action, {"action": ..., "reason": ...}, rather than a map of patterns.
func isAction(raw json.RawMessage) bool {
	var entry struct {
		Action *string `json:"action"`
	}

	return json.Unmarshal(raw, &entry) == nil && entry.Action != nil
}

func rankDefault(key string) int {
	if key == "*" {
		return 1
	}

	return 0
}

// rule reads one value: "allow", or {"action": "deny", "reason": "..."}.
func rule(tool, pattern string, raw json.RawMessage) (Rule, error) {
	var action Action

	err := json.Unmarshal(raw, &action)
	if err == nil && slices.Contains([]Action{Allow, Ask, Deny}, action) {
		return Rule{Tool: tool, Pattern: pattern, Action: action}, nil
	}

	var entry struct {
		Action Action `json:"action"`
		Reason string `json:"reason"`
	}

	err = json.Unmarshal(raw, &entry)
	if err != nil || !slices.Contains([]Action{Allow, Ask, Deny}, entry.Action) {
		return Rule{}, fmt.Errorf("%w for %s %s: %s", errUnknownAction, tool, pattern, raw)
	}

	return Rule{Tool: tool, Pattern: pattern, Action: entry.Action, Reason: entry.Reason}, nil
}

type pair struct {
	key   string
	value json.RawMessage
}

// ordered decodes a JSON object keeping its keys in order, which encoding/json's maps lose.
func ordered(raw json.RawMessage) ([]pair, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))

	tok, err := dec.Token()
	if err != nil || tok != json.Delim('{') {
		return nil, fmt.Errorf("%w: want an object, got %s", errPermissionAction, raw)
	}

	var out []pair

	for dec.More() {
		tok, err = dec.Token()
		if err != nil {
			return nil, fmt.Errorf("read key: %w", err)
		}

		key, _ := tok.(string)

		var value json.RawMessage

		err = dec.Decode(&value)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", key, err)
		}

		out = append(out, pair{key: key, value: bytes.TrimSpace(value)})
	}

	return out, nil
}
