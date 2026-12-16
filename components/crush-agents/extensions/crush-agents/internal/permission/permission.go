// Package permission decides whether a tool call may run: allow, ask or deny, from ordered rules keyed by tool name
// and, for shell and file tools, by one glob matcher over the command or path. The last matching rule wins.
package permission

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

// Config is the base permission file: whether its rules apply, yolo mode and the ordered rules.
type Config struct {
	Enabled bool
	Yolo    bool
	Policy  Policy
}

// BasePolicy is Policy when Enabled, else the empty policy that allows every call.
func (c Config) BasePolicy() Policy {
	if !c.Enabled {
		return Policy{}
	}

	return c.Policy
}

// Evaluate returns the base policy's decision, turning a final ask into allow under yolo mode. A disabled file allows
// everything.
func (c Config) Evaluate(tool string, input map[string]any) Decision {
	d := c.BasePolicy().Evaluate(tool, input)
	if c.Enabled && c.Yolo && d.Action == Ask {
		d.Action = Allow
	}

	return d
}

// Path is the permission file under the agent directory.
func Path(agentDir string) string { return filepath.Join(agentDir, "pig-crush", "permissions.json") }

// Load reads the permission file at path; a missing file is the zero policy. Its format is pigpen's:
//
//	{"enabled": true, "yoloMode": false, "permission": {"*": "ask", "bash": {"*": "ask", "git status": "allow",
//	 "npm *": {"action": "deny", "reason": "Use pnpm instead"}}, "write": "deny"}}
func Load(path string) (Config, error) {
	data, err := os.ReadFile(path) //nolint:gosec // pig-crush's own settings file
	if errors.Is(err, os.ErrNotExist) {
		return Config{}, nil
	}

	if err != nil {
		return Config{}, fmt.Errorf("read %s: %w", path, err)
	}

	var raw struct {
		Enabled    bool            `json:"enabled"`
		Yolo       bool            `json:"yoloMode"`
		Permission json.RawMessage `json:"permission"`
	}

	err = json.Unmarshal(data, &raw)
	if err != nil {
		return Config{}, fmt.Errorf("decode %s: %w", path, err)
	}

	rules, err := parseRules(raw.Permission)
	if err != nil {
		return Config{}, fmt.Errorf("decode %s: %w", path, err)
	}

	return Config{Enabled: raw.Enabled, Yolo: raw.Yolo, Policy: Policy{Rules: rules}}, nil
}

// Decision is the outcome of Evaluate.
type Decision struct {
	Action Action

	// Rule is the rule that decided; nil when none matched and the call is allowed.
	Rule *Rule

	// Subject is the command or path that was matched, if any.
	Subject string
}

// Evaluate returns the most restrictive action for the call across its subjects and parents. With no match the call
// is allowed.
func (p Policy) Evaluate(tool string, input map[string]any) Decision {
	subjects, kind := callSubjects(tool, input)
	worst := Decision{Action: Allow, Subject: strings.Join(subjects, " ; ")}

	for _, subject := range subjects {
		d := p.decide(tool, input, subject, kind)
		if moreRestrictive(d, worst) {
			worst = d
		}
	}

	for _, parent := range p.Parents {
		d := parent.Evaluate(tool, input)
		if moreRestrictive(d, worst) {
			worst = d
		}
	}

	return worst
}

func moreRestrictive(d, worst Decision) bool {
	if d.Action.rank() != worst.Action.rank() {
		return d.Action.rank() > worst.Action.rank()
	}

	return worst.Rule == nil && d.Rule != nil
}

func (p Policy) decide(tool string, input map[string]any, subject string, kind Kind) Decision {
	d := Decision{Action: Allow, Subject: subject}

	for i := range p.Rules {
		r := &p.Rules[i]
		if !matchesTool(r.Tool, tool, input) {
			continue
		}

		if r.Pattern != "" && (kind == KindNone || !matchSubject(r.Pattern, subject, kind)) {
			continue
		}

		d.Action, d.Rule = r.Action, r
	}

	return d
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

	return (action == "" || action == callAction) &&
		glob.Match(ruleTool, callTool, glob.Options{Dot: true, NoCase: true})
}

// matchSubject matches pattern against subject with the single glob matcher. A trailing " *" also matches the bare
// command, and a leading ~ or $HOME is the home directory.
func matchSubject(pattern, subject string, kind Kind) bool {
	pattern = home(pattern)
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

// The choices of the permission prompt, in its order.
const (
	// AllowOnce lets the one pending call run.
	AllowOnce = "Allow"

	// AllowSession lets the call run and remembers the answer for the rest of the session.
	AllowSession = "Allow for this session"

	// DenyCall stops the pending call and tells the model it was refused.
	DenyCall = "Deny"

	// DenyReason asks why the call is denied and passes the reason to the model.
	DenyReason = "Deny with a reason"
)

// Choices are the permission prompt's options.
var Choices = []string{AllowOnce, AllowSession, DenyCall, DenyReason} //nolint:gochecknoglobals // fixed choices

// Title is the permission prompt's one-line title: "Allow bash? git push (rule bash git push *)".
func Title(tool, subject, rule string) string {
	if subject == "" {
		subject = "(no arguments)"
	}

	return fmt.Sprintf("Allow %s? %s (rule %s)", visible(tool), visible(subject), visible(rule))
}

// visible is s with every control character shown in caret notation ("^[" for ESC, "^J" for a newline, "^?" for
// DEL), so the text the model wrote cannot move the cursor, recolour or rewrite the approval dialog.
func visible(s string) string {
	var b strings.Builder

	for _, r := range s {
		switch {
		case r < firstPrintable:
			_, _ = b.WriteString("^" + string(r+caretOffset)) // writes to a [strings.Builder] cannot fail
		case r == del:
			_, _ = b.WriteString("^?") // writes to a [strings.Builder] cannot fail
		case r >= firstC1 && r < afterC1: // C1 controls, CSI among them
			_, _ = fmt.Fprintf(&b, "\\u%04x", r) // writes to a [strings.Builder] cannot fail
		default:
			_, _ = b.WriteRune(r) // writes to a [strings.Builder] cannot fail
		}
	}

	return b.String()
}

const (
	firstPrintable = 0x20
	caretOffset    = 0x40 // ^A is 0x01 + 0x40
	del            = 0x7f
	firstC1        = 0x80
	afterC1        = 0xa0
)

// Grant is what a session remembers after "Allow for this session": the tool and the subject that asked, so a later
// call with the same tool and subject is allowed without asking. It is empty when nothing was matched, though an ask
// always comes from a rule.
func Grant(tool string, d Decision) string {
	return tool + "\x00" + d.Subject
}

// Rule is one entry. Tool is a glob over tool names; Pattern, when set, a glob over the call's subject.
type Rule struct {
	// Tool is a tool name glob.
	Tool string `json:"tool"`
	// Pattern is a glob over the call's subject (command or path); empty matches any.
	Pattern string `json:"pattern,omitempty"`
	Action  Action `json:"action"`
	// Reason is the message a deny gives the model.
	Reason string `json:"reason,omitempty"`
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
