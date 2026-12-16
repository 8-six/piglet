// Package crushpermissions is the crush-permissions extension of pig-crush: the permission gate, after pigpen's
// permissions component: allow, ask and deny rules over each tool call of the main session, in pigpen's file format,
// with an approval dialog the frontend draws as Crush's. crush-agents keeps its own rules for its modes and subagents.
package crushpermissions

import (
	"bytes"
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"

	"github.com/8-six/pig-crush/extensions/crush-shared/settingspage"
	"github.com/8-six/pig-crush/extensions/crush-shared/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"mvdan.cc/sh/v3/syntax"
)

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("crush-permissions")

	g := &gate{}

	e.OnEvent(sdk.EventToolCall, g.toolCall)
	e.OnEvent(sdk.EventSessionStart, func(ctx sdk.Context, _ map[string]any) (any, error) {
		g.reset()

		if g.file() != "" {
			g.announce(ctx)
		}

		return nil, nil //nolint:nilnil // PiG handler
	})

	return e
}

// announce publishes the settings page, now and whenever the pages are asked for again.
func (g *gate) announce(ctx sdk.Context) {
	g.pages.Announce(ctx, settingsPage(g.file()))
}

func settingsPage(file string) settingspage.Tab {
	field := func(key, label, kind string, def any, help string) settingspage.Field {
		return settingspage.Field{Key: key, Label: label, Type: kind, Default: def, Help: help}
	}

	return settingspage.Tab{
		ID: "crush-permissions", Title: "Permissions", Order: pageOrder, File: file,
		Note: "Saved to " + file + ". Rules go in its \"permission\" map, in pigpen's format: a tool, or a tool " +
			"with wildcard patterns over its command or path, set to allow, ask or deny; the last matching rule wins. " +
			"A convenience, not a sandbox: docs/ref/permissions.md lists what a rule cannot catch.",
		Groups: []settingspage.Group{{Title: "Permissions", Fields: []settingspage.Field{
			field("enabled", "Permission rules", "bool", false, "Check each tool call against the rules."),
			field("yoloMode", "Yolo mode", "bool", false, "Allow what the rules would ask about."),
			field("permission.*", "Default", "string", "", "allow, ask or deny for a call no rule names; empty allows."),
		}}},
	}
}

const pageOrder = 45 // before Checkpoints

// The approval dialog's choices, in its order.
const (
	AllowOnce    = "Allow"
	AllowSession = "Allow for this session"
	DenyCall     = "Deny"
	DenyReason   = "Deny with a reason"
)

// Choices are the approval dialog's items.
func Choices() []string { return []string{AllowOnce, AllowSession, DenyCall, DenyReason} }

// Title is the dialog's title, "Allow bash?
func Title(tool, subject, rule string) string {
	if subject == "" {
		subject = "(no arguments)"
	}

	return fmt.Sprintf("Allow %s? %s (rule %s)", visible(tool), visible(subject), visible(rule))
}

// visible is s with every control character shown in caret notation ("^[" for ESC, "^J" for a newline, "^?" for DEL),
// so the text the model wrote cannot move the cursor, recolour or rewrite the approval dialog: the user sees exactly
// what will run.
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

// The control ranges visible shows: C0 below a space, DEL, and C1.
const (
	firstPrintable = 0x20
	caretOffset    = 0x40 // ^A is 0x01 + 0x40
	del            = 0x7f
	firstC1        = 0x80
	afterC1        = 0xa0
)

// gate decides each tool call of the main session. It holds the approvals given "for this session".
type gate struct {
	path  string                 // the policy file; "" reads it from the agent directory
	pages settingspage.Announcer // publishes the settings page

	mu      sync.Mutex // guards granted and the cache below
	granted map[string]bool

	// The policy read last, kept until the file's modification time or size changes.
	cached  Policy
	loadErr error
	stamp   string
}

// policy is the policy file's rules, read again only when the file changed.
func (g *gate) policy() (p Policy, fresh bool, err error) {
	file := g.file()

	stamp := "missing"

	info, statErr := os.Stat(file)
	if statErr == nil {
		stamp = info.ModTime().String() + "/" + strconv.FormatInt(info.Size(), 10)
	}

	g.mu.Lock()
	defer g.mu.Unlock()

	if stamp == g.stamp {
		return g.cached, false, g.loadErr
	}

	g.cached, g.loadErr = Load(file)
	g.stamp = stamp

	return g.cached, true, g.loadErr
}

// toolCall is the tool_call handler: nil lets the call run, a block result stops it with a reason for the model.
func (g *gate) toolCall(ctx sdk.Context, data map[string]any) (any, error) {
	if g.file() == "" {
		return nil, nil //nolint:nilnil // no agent directory, no policy
	}

	policy, fresh, err := g.policy()
	if err != nil {
		if fresh && ctx.HasUI() {
			ctx.Notify("permissions: "+err.Error()+"; every call is allowed until the file is fixed", "warning")
		}

		return nil, nil //nolint:nilnil // a broken file must not stop the session
	}

	tool := strings.TrimSpace(value.As[string](data["toolName"]))
	input, _ := data["input"].(map[string]any)

	d := policy.Decide(tool, input)

	if d.Action == Deny {
		return block(denied(tool, d)), nil
	}

	if d.Action == Ask {
		return g.ask(ctx, tool, d)
	}

	return nil, nil //nolint:nilnil // a nil result lets the call run
}

// ask puts the call to the user. With no UI it is denied, fail-closed.
func (g *gate) ask(ctx sdk.Context, tool string, d Decision) (any, error) {
	key := tool + "\x00" + d.Subject
	if g.isGranted(key) {
		return nil, nil //nolint:nilnil // granted for the session
	}

	if !ctx.HasUI() {
		return block("The " + tool + " call needs approval and there is nobody to ask. Ask the user in chat."), nil
	}

	answer, ok, err := ctx.Select(Title(tool, d.Subject, ruleText(d)), Choices())
	if err != nil {
		return block("The approval dialog failed: " + err.Error()), nil //nolint:nilerr // fail closed
	}

	choice, _ := answer.(string)
	if !ok {
		choice = DenyCall
	}

	return g.answered(ctx, tool, key, choice), nil
}

// answered is the tool_call result for the user's choice: nil lets the call run.
func (g *gate) answered(ctx sdk.Context, tool, key, choice string) any {
	switch choice {
	case AllowOnce:
		return nil
	case AllowSession:
		g.grant(key)

		return nil
	case DenyReason:
		reason, given, _ := ctx.Input("Why deny this "+tool+" call?", "Tell the agent what to do instead")
		if text, isText := reason.(string); given && isText && strings.TrimSpace(text) != "" {
			return block("The user denied this " + tool + " call: " + strings.TrimSpace(text))
		}
	default:
	}

	return block("The user denied this " + tool + " call. Ask them how to proceed instead of retrying.")
}

// file is the policy file: the one set for a test, else the agent directory's.
func (g *gate) file() string {
	if g.path != "" {
		return g.path
	}

	dir, err := sdk.AgentDir()
	if err != nil || dir == "" {
		return ""
	}

	return Path(dir)
}

func (g *gate) isGranted(key string) bool {
	g.mu.Lock()
	defer g.mu.Unlock()

	return g.granted[key]
}

func (g *gate) grant(key string) {
	g.mu.Lock()
	defer g.mu.Unlock()

	if g.granted == nil {
		g.granted = map[string]bool{}
	}

	g.granted[key] = true
}

// reset forgets the session's approvals, at the start of another session.
func (g *gate) reset() {
	g.mu.Lock()
	g.granted = nil
	g.mu.Unlock()
}

// denied is the reason a deny gives the model: the rule's own reason, or which rule denied.
func denied(tool string, d Decision) string {
	if d.Rule != nil && d.Rule.Reason != "" {
		return "Permission denied for " + tool + ": " + d.Rule.Reason
	}

	return "Permission denied for " + tool + " by rule " + ruleText(d) + ". Do not retry it."
}

func ruleText(d Decision) string {
	if d.Rule == nil {
		return "*"
	}

	if d.Rule.Pattern == "" {
		return d.Rule.Tool
	}

	return d.Rule.Tool + " " + d.Rule.Pattern
}

// block is a tool_call result that stops the call with reason.
func block(reason string) map[string]any { return map[string]any{"block": true, "reason": reason} }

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

// Decide is the action for tool called with input.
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
func Load(file string) (Policy, error) {
	data, err := os.ReadFile(file) //nolint:gosec // pig-crush's own settings file
	if errors.Is(err, os.ErrNotExist) {
		return Policy{}, nil
	}

	if err != nil {
		return Policy{}, fmt.Errorf("read %s: %w", file, err)
	}

	var settings struct {
		Enabled    bool            `json:"enabled"`
		Yolo       bool            `json:"yoloMode"`
		Permission json.RawMessage `json:"permission"`
	}

	err = json.Unmarshal(data, &settings)
	if err != nil {
		return Policy{}, fmt.Errorf("decode %s: %w", file, err)
	}

	rules, err := parseRules(settings.Permission)
	if err != nil {
		return Policy{}, fmt.Errorf("decode %s: %w", file, err)
	}

	return Policy{Enabled: settings.Enabled, Yolo: settings.Yolo, Rules: rules}, nil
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

		key, _ := tok.(string)

		var raw json.RawMessage

		err = dec.Decode(&raw)
		if err != nil {
			return nil, fmt.Errorf("read %s: %w", key, err)
		}

		out = append(out, pair{key: key, value: bytes.TrimSpace(raw)})
	}

	return out, nil
}

// Subjects are what a call's rules match: each command of a bash line, the path of a file tool, the pattern of a
// search, or "" for a tool decided by its name alone.
func Subjects(tool string, input map[string]any) []string {
	if tool == "bash" {
		if commands := Commands(strings.TrimSpace(value.As[string](input["command"]))); len(commands) > 0 {
			return commands
		}

		return []string{strings.TrimSpace(value.As[string](input["command"]))}
	}

	for _, key := range []string{"path", "file_path", "pattern", "url", "query"} {
		if s := strings.TrimSpace(value.As[string](input[key])); s != "" {
			return []string{s}
		}
	}

	return []string{""}
}

// Commands are the simple commands of a shell line, each with its words joined by one space, so "a && b | c" is three.
func Commands(line string) []string {
	return splitLine(line, 0)
}

// maxNesting bounds how deep "bash -c" scripts are unwrapped.
const maxNesting = 4

func splitLine(line string, depth int) []string {
	f, err := syntax.NewParser().Parse(strings.NewReader(line), "")
	if err != nil {
		return []string{strings.TrimSpace(line)}
	}

	var out []string

	syntax.Walk(f, func(node syntax.Node) bool {
		call, ok := node.(*syntax.CallExpr)
		if !ok || len(call.Args) == 0 {
			return true
		}

		words := make([]string, 0, len(call.Args))
		for _, w := range call.Args {
			words = append(words, line[w.Pos().Offset():w.End().Offset()])
		}

		out = append(out, strings.Join(words, " "))
		out = append(out, unwrapped(call, words, depth)...)

		return true
	})

	return out
}

// unwrapped is what a call runs under its wrappers: the bare command, and the commands of a script it runs.
func unwrapped(call *syntax.CallExpr, words []string, depth int) []string {
	inner := strip(words)

	var out []string

	if len(inner) > 0 && !slices.Equal(inner, words) {
		out = append(out, strings.Join(inner, " "))
	}

	if script, ok := scriptOf(call, len(words)-len(inner)); ok && depth < maxNesting {
		out = append(out, splitLine(script, depth+1)...)
	}

	return out
}

// strip drops the wrappers and their options from the front of words and the directory from the program's name.
func strip(words []string) []string {
	for len(words) > 0 {
		name := path.Base(words[0])

		switch {
		case wrappers[name] != nil:
			words = skipOptions(words[1:], wrappers[name])
		case name == "timeout" && len(words) > 1:
			words = skipOptions(words[1:], []string{"-s", "-k"})
			if len(words) > 0 {
				words = words[1:] // the duration
			}
		default:
			return append([]string{name}, words[1:]...)
		}
	}

	return words
}

// skipOptions drops the options and variable assignments at the front of words; an option in valued also drops the
// word after it, its value.
func skipOptions(words, valued []string) []string {
	for len(words) > 0 && (strings.HasPrefix(words[0], "-") || strings.Contains(words[0], "=")) {
		if slices.Contains(valued, words[0]) && len(words) > 1 {
			words = words[1:]
		}

		words = words[1:]
	}

	return words
}

// wrappers run the command after their options, each with the options that take a separate value.
var wrappers = map[string][]string{ //nolint:gochecknoglobals // fixed set
	"sudo": {"-u", "-g", "-h", "-p", "-C", "-D", "-U", "-r", "-t", "-T"}, "doas": {"-u", "-C"},
	"env": {"-u", "-C", "-S"}, "command": {}, "builtin": {}, "exec": {"-a"}, "nice": {"-n"}, "nohup": {},
	"time": {"-f", "-o"}, "stdbuf": {"-i", "-o", "-e"}, "ionice": {"-c", "-n", "-p"}, "setsid": {},
}

// scriptOf is the script a call runs as a string: the argument of "bash -c" (or sh, zsh, dash) or of eval, when it is a
// plain or quoted literal. skip is how many wrapper words lead the call.
func scriptOf(call *syntax.CallExpr, skip int) (string, bool) {
	args := call.Args[skip:]
	if len(args) < 2 { //nolint:mnd // a program and its script
		return "", false
	}

	name := path.Base(args[0].Lit())
	if name == "" {
		name = path.Base(literal(args[0]))
	}

	switch {
	case name == "eval":
		return literal(args[1]), true
	case shells[name] && len(args) > 2 && strings.HasPrefix(literal(args[1]), "-") &&
		strings.Contains(literal(args[1]), "c"):
		return literal(args[2]), true
	default:
		return "", false
	}
}

//nolint:gochecknoglobals // a fixed set
var shells = map[string]bool{"sh": true, "bash": true, "zsh": true, "dash": true, "ksh": true}

// literal is a word's text with its quotes removed, "" when part of it is expanded at run time.
func literal(w *syntax.Word) string {
	var b strings.Builder

	for _, part := range w.Parts {
		switch p := part.(type) {
		case *syntax.Lit:
			_, _ = b.WriteString(p.Value) // writes to a [strings.Builder] cannot fail
		case *syntax.SglQuoted:
			_, _ = b.WriteString(p.Value) // writes to a [strings.Builder] cannot fail
		case *syntax.DblQuoted:
			for _, inner := range p.Parts {
				lit, ok := inner.(*syntax.Lit)
				if !ok {
					return ""
				}

				_, _ = b.WriteString(lit.Value) // writes to a [strings.Builder] cannot fail
			}
		default:
			return ""
		}
	}

	return b.String()
}

// Match reports whether s matches pattern: "*" is any run of characters, "?" one character, a trailing " *" also
// matches the bare command, and a leading "~" or "$HOME" is the home directory.
func Match(pattern, s string) bool {
	pattern = home(pattern)

	if strings.HasSuffix(pattern, " *") && s == strings.TrimSuffix(pattern, " *") {
		return true
	}

	return wildcard(pattern, s)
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

// wildcard matches "*" and "?" over runes, with backtracking on the last star only.
func wildcard(pattern, s string) bool {
	p, t := []rune(pattern), []rune(s)
	pi, ti, star, mark := 0, 0, -1, 0

	for ti < len(t) {
		switch {
		case pi < len(p) && (p[pi] == '?' || p[pi] == t[ti]):
			pi++
			ti++
		case pi < len(p) && p[pi] == '*':
			star, mark = pi, ti
			pi++
		case star >= 0:
			pi = star + 1
			mark++
			ti = mark
		default:
			return false
		}
	}

	for pi < len(p) && p[pi] == '*' {
		pi++
	}

	return pi == len(p)
}
