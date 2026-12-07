package crushpermissions

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Action is a rule's verdict.
type Action string

// The actions, from the most permissive to the most restrictive.
const (
	Allow Action = "allow"
	Ask   Action = "ask"
	Deny  Action = "deny"
)

// rank orders the actions so the most restrictive of several wins.
func (a Action) rank() int {
	switch a {
	case Deny:
		return 2 //nolint:mnd // the order of the three actions
	case Ask:
		return 1
	case Allow:
		return 0
	}

	return 0
}

// Rule is one entry of the permission map: a tool (or "*"), a wildcard over the call's subject, its action and the
// reason a deny gives.
type Rule struct {
	Tool    string
	Pattern string
	Action  Action
	Reason  string
}

// Policy is pigpen's permission file: the rules in file order, where the last matching rule wins, and yolo mode, which
// turns every ask into an allow. The zero value allows everything.
type Policy struct {
	Enabled bool
	Yolo    bool
	Rules   []Rule
}

// Decision is the verdict on one call and the rule that gave it; Rule is nil when no rule matched.
type Decision struct {
	Action  Action
	Subject string
	Rule    *Rule
}

// Decide is the action for tool called with input. A bash line is split into its commands, each decided on its own, and
// the most restrictive wins. With no matching rule the call is allowed.
func (p Policy) Decide(tool string, input map[string]any) Decision {
	if !p.Enabled {
		return Decision{Action: Allow}
	}

	subjects := Subjects(tool, input)
	worst := Decision{Action: Allow, Subject: strings.Join(subjects, " ; ")}

	for _, subject := range subjects {
		d := p.decideOne(tool, subject)
		if d.Action.rank() > worst.Action.rank() || (worst.Rule == nil && d.Rule != nil && d.Action == worst.Action) {
			worst = d
		}
	}

	if worst.Action == Ask && p.Yolo {
		worst.Action = Allow
	}

	return worst
}

func (p Policy) decideOne(tool, subject string) Decision {
	d := Decision{Action: Allow, Subject: subject}

	for i := range p.Rules {
		r := &p.Rules[i]
		if (r.Tool == "*" || Match(r.Tool, tool)) && (r.Pattern == "" || Match(r.Pattern, subject)) {
			d.Action, d.Rule = r.Action, r
		}
	}

	return d
}

// ErrAction reports an action that is not allow, ask or deny.
var ErrAction = errors.New("unknown permission action")

// Load reads the policy file at path; a missing file is the zero policy. Its format is pigpen's:
//
//	{"enabled": true, "yoloMode": false, "permission": {"*": "ask", "bash": {"*": "ask", "git status": "allow",
//	 "npm *": {"action": "deny", "reason": "Use pnpm instead"}}, "write": "deny"}}
func Load(path string) (Policy, error) {
	data, err := os.ReadFile(path) //nolint:gosec // pig-crush's own settings file
	if errors.Is(err, os.ErrNotExist) {
		return Policy{}, nil
	}

	if err != nil {
		return Policy{}, fmt.Errorf("read %s: %w", path, err)
	}

	var file struct {
		Enabled    bool            `json:"enabled"`
		Yolo       bool            `json:"yoloMode"`
		Permission json.RawMessage `json:"permission"`
	}

	err = json.Unmarshal(data, &file)
	if err != nil {
		return Policy{}, fmt.Errorf("decode %s: %w", path, err)
	}

	rules, err := parseRules(file.Permission)
	if err != nil {
		return Policy{}, fmt.Errorf("decode %s: %w", path, err)
	}

	return Policy{Enabled: file.Enabled, Yolo: file.Yolo, Rules: rules}, nil
}

// Path is the policy file under the agent directory.
func Path(agentDir string) string { return filepath.Join(agentDir, "pig-crush", "permissions.json") }

// parseRules reads the permission map in file order: a tool's value is an action, or a map of subject patterns to an
// action or {"action", "reason"}.
func parseRules(raw json.RawMessage) ([]Rule, error) {
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, nil
	}

	tools, err := ordered(raw)
	if err != nil {
		return nil, err
	}

	// The top-level "*" is the default wherever the file puts it, so every other rule overrides it.
	slices.SortStableFunc(tools, func(a, b pair) int { return cmp.Compare(rankDefault(b.key), rankDefault(a.key)) })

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
		if pattern == "*" {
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
	var entry struct {
		Action Action `json:"action"`
		Reason string `json:"reason"`
	}

	err := json.Unmarshal(raw, &entry.Action)
	if err != nil {
		err = json.Unmarshal(raw, &entry)
	}

	if err != nil || !slices.Contains([]Action{Allow, Ask, Deny}, entry.Action) {
		return Rule{}, fmt.Errorf("%w for %s %s: %s", ErrAction, tool, pattern, raw)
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
		return nil, fmt.Errorf("%w: want an object, got %s", ErrAction, raw)
	}

	var out []pair

	for dec.More() {
		tok, err = dec.Token()
		if err != nil {
			return nil, fmt.Errorf("read key: %w", err)
		}

		key, _ := tok.(string) //nolint:revive // an object key is always a string

		var value json.RawMessage

		err = dec.Decode(&value)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", key, err)
		}

		out = append(out, pair{key: key, value: bytes.TrimSpace(value)})
	}

	return out, nil
}
