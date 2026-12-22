package permission

import (
	"os"
	"path/filepath"
	"testing"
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
	return cfg.Evaluate("", tool, input)
}

func TestEvaluate_RuleOrderWildcardDefaultAndReasons(t *testing.T) {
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

func TestAction_YoloTurnsAskIntoAllowButKeepsDeny(t *testing.T) {
	cfg := writeConfig(t, filepath.Join(t.TempDir(), policyFile),
		`{"enabled":true,"yoloMode":true,"permission":{"bash":"ask","write":"deny"}}`)

	if d := decide(cfg, toolBash, shellInput("ls")); d.Action != Allow {
		t.Fatalf("yolo ask = %+v; want allow", d)
	}

	if d := decide(cfg, toolWrite, pathInput(fileA)); d.Action != Deny {
		t.Fatalf("yolo deny = %+v; want deny", d)
	}

	if d := cfg.Policy.Evaluate("", toolBash, shellInput("ls")); d.Action != Ask {
		t.Fatalf("raw Policy.Evaluate = %+v; want ask", d)
	}
}

func TestPolicy_MostRestrictiveAndIntersection(t *testing.T) {
	cfg := permissionConfig(t, `{"bash":{"rm *":"deny","git push *":"ask"}}`)

	d := decide(cfg, toolBash, shellInput("echo ok && git push && rm x"))
	if d.Action != Deny || d.Rule.Pattern != "rm *" {
		t.Fatalf("multiple commands = %+v; want the rm deny", d)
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
			d := tc.policy.Evaluate("", toolBash, shellInput("ls"))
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
