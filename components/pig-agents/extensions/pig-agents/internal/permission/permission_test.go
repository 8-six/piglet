package permission

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"gopkg.in/yaml.v3"
)

const (
	toolRead  = "read"
	toolWrite = "write"
	toolEdit  = "edit"
	toolBash  = "bash"
	toolAgent = "agent"

	policyFile = "permissions.json"
	fileA      = "a.txt"
	sourceBase = "base"
	sourceMode = "mode"
	runAction  = "run"
)

func writeConfig(t *testing.T, path, data string) Config {
	t.Helper()

	err := os.WriteFile(path, []byte(data), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	cfg, err := Load(path)
	if err != nil {
		t.Fatal(err)
	}

	return cfg
}

func permissionConfig(t *testing.T, permission string) Config {
	t.Helper()

	return writeConfig(t, filepath.Join(t.TempDir(), policyFile),
		`{"enabled":true,"permission":`+permission+`}`)
}

func shellInput(command string) map[string]any {
	return map[string]any{"command": command}
}

func pathInput(path string) map[string]any {
	return map[string]any{"path": path}
}

func decide(cfg Config, tool string, input map[string]any) Decision {
	return cfg.Evaluate(tool, input)
}

func TestPathAndLoadStates(t *testing.T) {
	dir := t.TempDir()
	wantPath := filepath.Join(dir, "pig-agents", policyFile)

	if got := Path(dir); got != wantPath {
		t.Fatalf("Path = %q; want %q", got, wantPath)
	}

	cfg, err := Load(filepath.Join(dir, "missing.json"))
	if err != nil || cfg.Enabled || len(cfg.Policy.Rules) != 0 {
		t.Fatalf("missing file = %+v, %v; want zero config", cfg, err)
	}

	disabled := writeConfig(t, filepath.Join(dir, "disabled.json"),
		`{"enabled":false,"yoloMode":true,"permission":{"bash":"deny"}}`)
	if got := decide(disabled, toolBash, shellInput("rm -rf x")).Action; got != Allow {
		t.Fatalf("disabled file = %s; want allow", got)
	}

	for _, raw := range []string{`{`, `{"permission":{"bash":"maybe"}}`, `{"permission":{"bash":[]}}`} {
		path := filepath.Join(t.TempDir(), "broken.json")

		err = os.WriteFile(path, []byte(raw), 0o600)
		if err != nil {
			t.Fatal(err)
		}

		_, err = Load(path)
		if err == nil {
			t.Fatalf("Load(%s) succeeded; want an error", raw)
		}
	}
}

func TestRuleOrderWildcardDefaultAndReasons(t *testing.T) {
	cfg := permissionConfig(t, `{
		"write": "deny",
		"bash": {
			"*": "ask",
			"git status": "allow",
			"npm *": {"action": "deny", "reason": "Use pnpm instead"}
		},
		"*": "ask"
	}`)

	cases := []struct {
		name     string
		tool     string
		input    map[string]any
		want     Action
		wantRule string
		reason   string
	}{
		{name: "tool default", tool: toolRead, want: Ask, wantRule: "*"},
		{name: "specific tool", tool: toolWrite, input: pathInput(fileA), want: Deny, wantRule: toolWrite},
		{name: "bash default", tool: toolBash, input: shellInput("ls"), want: Ask, wantRule: toolBash},
		{
			name: "last pattern wins", tool: toolBash, input: shellInput("git status"),
			want: Allow, wantRule: "bash git status",
		},
		{
			name: "reason kept", tool: toolBash, input: shellInput("npm install"),
			want: Deny, wantRule: "bash npm *", reason: "Use pnpm instead",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := decide(cfg, tc.tool, tc.input)
			if d.Action != tc.want || d.Rule == nil {
				t.Fatalf("decision = %+v; want %s by %q", d, tc.want, tc.wantRule)
			}

			if got := ruleLabel(d.Rule); got != tc.wantRule {
				t.Fatalf("rule = %q; want %q", got, tc.wantRule)
			}

			if d.Rule.Reason != tc.reason {
				t.Fatalf("reason = %q; want %q", d.Rule.Reason, tc.reason)
			}
		})
	}
}

func ruleLabel(r *Rule) string {
	if r.Pattern == "" {
		return r.Tool
	}

	return r.Tool + " " + r.Pattern
}

func TestYoloTurnsAskIntoAllowButKeepsDeny(t *testing.T) {
	cfg := writeConfig(t, filepath.Join(t.TempDir(), policyFile),
		`{"enabled":true,"yoloMode":true,"permission":{"bash":"ask","write":"deny"}}`)

	if d := decide(cfg, toolBash, shellInput("ls")); d.Action != Allow {
		t.Fatalf("yolo ask = %+v; want allow", d)
	}

	if d := decide(cfg, toolWrite, pathInput(fileA)); d.Action != Deny {
		t.Fatalf("yolo deny = %+v; want deny", d)
	}

	if d := cfg.Policy.Evaluate(toolBash, shellInput("ls")); d.Action != Ask {
		t.Fatalf("raw Policy.Evaluate = %+v; want ask", d)
	}
}

func TestShellSubjectsWrappersAndScripts(t *testing.T) {
	cfg := permissionConfig(t, `{"bash":{"rm *":"deny","git push *":"ask"}}`)

	cases := []struct {
		name    string
		command string
		want    Action
	}{
		{name: "split line", command: "echo ok && git push origin main", want: Ask},
		{name: "bare trailing pattern", command: "git push", want: Ask},
		{name: "sudo env and path", command: "sudo -u root env A=1 /bin/rm -rf x", want: Deny},
		{name: "timeout", command: "timeout 5 rm -rf x", want: Deny},
		{name: "bash c", command: `bash -c "echo ok; rm -rf x"`, want: Deny},
		{name: "sh c", command: "sh -lc 'rm -rf x'", want: Deny},
		{name: "eval", command: `eval "rm -rf x"`, want: Deny},
		{name: "allowed", command: "git status", want: Allow},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := decide(cfg, toolBash, shellInput(tc.command))
			if d.Action != tc.want {
				t.Fatalf("command %q = %+v; want %s", tc.command, d, tc.want)
			}
		})
	}
}

func TestSingleGlobMatcherForPathsAndTools(t *testing.T) {
	cfg := permissionConfig(t, `{
		"@(edit|write)": {"src/**/*.go": "deny", "README.{md,txt}": "ask"},
		"grep": {"TODO*": "ask"},
		"http_get": {"https://example.com/*": "deny"},
		"search": {"*secret*": "ask"},
		"read": {"*.env": "deny"}
	}`)

	cases := []struct {
		name  string
		tool  string
		input map[string]any
		want  Action
	}{
		{name: "path globstar", tool: toolWrite, input: map[string]any{"file_path": "src/a/b.go"}, want: Deny},
		{name: "path braces", tool: toolEdit, input: pathInput("README.txt"), want: Ask},
		{name: "pattern key", tool: "grep", input: map[string]any{"pattern": "TODO fix"}, want: Ask},
		{name: "url key", tool: "http_get", input: map[string]any{"url": "https://example.com/a"}, want: Deny},
		{name: "query key", tool: "search", input: map[string]any{"query": "my secret"}, want: Ask},
		{name: "file key", tool: toolRead, input: map[string]any{"file": "app.env"}, want: Deny},
		{name: "outside", tool: toolWrite, input: pathInput("other/a.go"), want: Allow},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if d := decide(cfg, tc.tool, tc.input); d.Action != tc.want {
				t.Fatalf("%s %v = %+v; want %s", tc.tool, tc.input, d, tc.want)
			}
		})
	}
}

func TestHomeExpansionInSubjects(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	cfg := permissionConfig(t, `{"write":{"~/.ssh/*":"deny","$HOME/notes/*":"ask"}}`)
	cases := []struct {
		path string
		want Action
	}{
		{path: filepath.Join(home, ".ssh", "id_rsa"), want: Deny},
		{path: filepath.Join(home, "notes", "today.md"), want: Ask},
		{path: filepath.Join(home, "notes", "sub", "today.md"), want: Allow},
	}

	for _, tc := range cases {
		if d := decide(cfg, toolWrite, pathInput(tc.path)); d.Action != tc.want {
			t.Fatalf("%s = %+v; want %s", tc.path, d, tc.want)
		}
	}
}

func TestMostRestrictiveAcrossSubjectsAndIntersection(t *testing.T) {
	cfg := permissionConfig(t, `{"bash":{"rm *":"deny","git push *":"ask"}}`)

	d := decide(cfg, toolBash, shellInput("echo ok && git push && rm x"))
	if d.Action != Deny || d.Subject != "rm x" {
		t.Fatalf("multiple commands = %+v; want deny on rm x", d)
	}

	baseAsk := Policy{Rules: []Rule{{Tool: toolBash, Action: Ask, Source: sourceBase}}}
	modeAllow := Policy{Rules: []Rule{{Tool: toolBash, Action: Allow, Source: sourceMode}}}
	modeAsk := Policy{Rules: []Rule{{Tool: toolBash, Action: Ask, Source: sourceMode}}}
	baseDeny := Policy{Rules: []Rule{{Tool: toolBash, Action: Deny, Source: sourceBase}}}
	modeDeny := Policy{Rules: []Rule{{Tool: toolBash, Action: Deny, Source: sourceMode}}}

	cases := []struct {
		name    string
		policy  Policy
		want    Action
		wantSrc string
	}{
		{name: "base ask beats mode allow", policy: baseAsk.Intersect(modeAllow), want: Ask, wantSrc: sourceBase},
		{name: "mode ask beats base allow", policy: modeAsk.Intersect(baseAsk), want: Ask, wantSrc: sourceMode},
		{name: "base deny beats mode allow", policy: baseDeny.Intersect(modeAllow), want: Deny, wantSrc: sourceBase},
		{name: "mode deny beats base allow", policy: modeDeny, want: Deny, wantSrc: sourceMode},
		{name: "Then lets later rules win", policy: baseAsk.Then(modeAllow), want: Allow, wantSrc: sourceMode},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			d := tc.policy.Evaluate(toolBash, shellInput("ls"))
			if d.Action != tc.want || d.Rule == nil || d.Rule.Source != tc.wantSrc {
				t.Fatalf("decision = %+v; want %s from %s", d, tc.want, tc.wantSrc)
			}
		})
	}

	if got := Ask.Unattended(); got != Deny {
		t.Fatalf("Ask.Unattended = %s; want deny", got)
	}

	if got := Allow.Unattended(); got != Allow {
		t.Fatalf("Allow.Unattended = %s; want allow", got)
	}
}

func TestLegacyAgentToolNames(t *testing.T) {
	cfg := permissionConfig(t, `{
		"agent_spawn": "allow",
		"crush_agent_stop": {"action": "deny", "reason": "No stops"}
	}`)

	cases := []struct {
		name   string
		action string
		want   Action
		reason string
	}{
		{name: "default run", want: Allow},
		{name: "explicit run", action: runAction, want: Allow},
		{name: "stop alias", action: "stop", want: Deny, reason: "No stops"},
		{name: "status unmatched", action: "status", want: Allow},
	}

	for _, tc := range cases {
		input := map[string]any{"prompt": "x"}
		if tc.action != "" {
			input["action"] = tc.action
		}

		d := decide(cfg, toolAgent, input)
		if d.Action != tc.want || (tc.reason != "" && (d.Rule == nil || d.Rule.Reason != tc.reason)) {
			t.Fatalf("%s = %+v; want %s", tc.name, d, tc.want)
		}
	}

	allow := ToolListPolicy([]string{toolRead, "crush_agent_stop"}, nil)
	if d := allow.Evaluate(toolAgent, map[string]any{"action": "stop"}); d.Action != Allow {
		t.Fatalf("allowed legacy stop = %+v; want allow", d)
	}

	if d := allow.Evaluate(toolAgent, map[string]any{"action": runAction}); d.Action != Deny {
		t.Fatalf("unlisted run = %+v; want deny", d)
	}

	denyNames := ToolListDenyNames([]string{"agent_steer", toolBash})
	if !slices.Equal(denyNames, []string{toolBash}) {
		t.Fatalf("ToolListDenyNames = %v; want [bash]", denyNames)
	}

	got := ToolNames([]string{"agent_spawn", toolRead, "crush_agent_stop"})
	if !slices.Equal(got, []string{toolAgent, toolRead, toolAgent}) {
		t.Fatalf("ToolNames = %v", got)
	}

	if got = ToolNames(nil); got != nil {
		t.Fatalf("ToolNames(nil) = %v; want nil", got)
	}
}

func TestFromNodeMatchesJSONPatternSemantics(t *testing.T) {
	var doc struct {
		Permission yaml.Node `yaml:"permission"`
	}

	err := yaml.Unmarshal([]byte(`permission:
  edit: ask
  bash:
    "*": allow
    "git push *": {action: deny, reason: No pushes}
  write: deny
  "*": ask
`), &doc)
	if err != nil {
		t.Fatal(err)
	}

	modePolicy, err := FromNode(&doc.Permission, "plan.mode")
	if err != nil {
		t.Fatal(err)
	}

	base := permissionConfig(t, `{
		"edit": "ask",
		"bash": {"*": "allow", "git push *": {"action": "deny", "reason": "No pushes"}},
		"write": "deny",
		"*": "ask"
	}`)

	cases := []struct {
		tool  string
		input map[string]any
		want  Action
	}{
		{tool: toolEdit, input: pathInput(fileA), want: Ask},
		{tool: toolWrite, input: pathInput(fileA), want: Deny},
		{tool: toolBash, input: shellInput("git push origin"), want: Deny},
		{tool: toolBash, input: shellInput("ls"), want: Allow},
		{tool: toolRead, input: pathInput(fileA), want: Ask},
	}

	for _, tc := range cases {
		modeDecision := modePolicy.Evaluate(tc.tool, tc.input)
		baseDecision := base.Evaluate(tc.tool, tc.input)

		if modeDecision.Action != tc.want || baseDecision.Action != tc.want {
			t.Fatalf("%s: mode=%+v base=%+v; want %s", tc.tool, modeDecision, baseDecision, tc.want)
		}

		if modeDecision.Rule.Reason != baseDecision.Rule.Reason {
			t.Fatalf("%s: reason mode=%q base=%q", tc.tool, modeDecision.Rule.Reason, baseDecision.Rule.Reason)
		}
	}
}

func TestFromNodeScalarAndErrors(t *testing.T) {
	var scalar struct {
		Permission yaml.Node `yaml:"permission"`
	}

	err := yaml.Unmarshal([]byte("permission: deny\n"), &scalar)
	if err != nil {
		t.Fatal(err)
	}

	p, err := FromNode(&scalar.Permission, "mode")
	if err != nil || p.Evaluate(toolRead, nil).Action != Deny {
		t.Fatalf("scalar permission = %+v, %v", p, err)
	}

	var doc struct {
		Permission yaml.Node `yaml:"permission"`
	}

	for _, raw := range []string{"permission: maybe\n", "permission: [allow]\n", "permission:\n  bash: [allow]\n"} {
		err = yaml.Unmarshal([]byte(raw), &doc)
		if err != nil {
			t.Fatal(err)
		}

		_, err = FromNode(&doc.Permission, "bad.mode")
		if err == nil {
			t.Fatalf("FromNode(%q) succeeded; want an error", raw)
		}
	}
}

func TestDialogChoicesAndControlEscaping(t *testing.T) {
	wantChoices := []string{AllowOnce, AllowSession, DenyCall, DenyReason}
	if !slices.Equal(Choices, wantChoices) {
		t.Fatalf("Choices = %v; want %v", Choices, wantChoices)
	}

	title := Title(toolBash, "echo \x1b[2J\u0085", "bash rm *")
	for _, want := range []string{"^[[2J", `\u0085`, "rule bash rm *"} {
		if !strings.Contains(title, want) {
			t.Fatalf("Title = %q; missing %q", title, want)
		}
	}

	if got := Title("todo", "", "todo"); !strings.Contains(got, "(no arguments)") {
		t.Fatalf("empty subject title = %q", got)
	}
}
