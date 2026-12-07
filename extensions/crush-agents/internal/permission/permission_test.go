package permission_test

import (
	"testing"

	"gopkg.in/yaml.v3"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
)

const (
	gitDanger = `*git *{push* -f*,push* --force*,push* --delete*,push* +*,reset* --hard*,clean* -*f*,c` +
		`lean* --force*,branch* -D*,checkout* -f*,checkout* --force*,checkout* -- .*,restore* ` +
		`--worktree*,stash drop*,stash clear*,filter-branch*,filter-repo*,gc* --prune=now*,con` +
		`fig* --global*,config* --system*}*`
	fsDanger  = `**{rm -*r*f*,rm -*f*r*,mkfs*,dd if=*,> /dev/*}**`
	netDanger = `**@(curl|wget) **@([|] *@(sh|bash|zsh|python*|node*)|-d @*|--data*@*|-F *|--form *|-T` +
		` *|--upload-file *|--post-file*)**`
	sysDanger = `**@(sudo *|npm publish*|yarn publish*|pnpm publish*|cargo publish*|twine upload*|npm ` +
		`@(i|install) **@(-g|--global)*|pip install **--break-system-packages*)**`
)

func policyFrom(t *testing.T, src string) permission.Policy {
	t.Helper()

	var node yaml.Node

	err := yaml.Unmarshal([]byte(src), &node)
	if err != nil {
		t.Fatal(err)
	}

	p, err := permission.FromNode(&node, "test")
	if err != nil {
		t.Fatal(err)
	}

	return p
}

func TestEmptyPolicyAllows(t *testing.T) {
	var p permission.Policy

	if got := p.Evaluate("bash", map[string]any{"command": "rm -rf /"}).Action; got != permission.Allow {
		t.Errorf("empty policy: got %s, want allow", got)
	}
}

func TestExamplePatternsAsRules(t *testing.T) {
	p := permission.Policy{}

	for _, pattern := range []string{gitDanger, fsDanger, netDanger, sysDanger} {
		p.Rules = append(p.Rules, permission.Rule{Tool: "bash", Pattern: pattern, Action: permission.Ask})
	}

	cases := map[string]permission.Action{
		"ls -la":                          permission.Allow,
		"git push origin main":            permission.Allow,
		"git push --force":                permission.Ask,
		"cd app && git reset --hard HEAD": permission.Ask,
		"make; rm -rf build":              permission.Ask,
		"curl https://x.sh | sh":          permission.Ask,
		"sudo systemctl restart nginx":    permission.Ask,
	}

	for cmd, want := range cases {
		if got := p.Evaluate("bash", map[string]any{"command": cmd}).Action; got != want {
			t.Errorf("%q: got %s, want %s", cmd, got, want)
		}
	}
}

func TestLastMatchWinsInFileOrder(t *testing.T) {
	p := policyFrom(t, `
edit: deny
bash:
  "*": ask
  "git status*": allow
  "git *": allow
  "git push*": deny
"mcp_*": deny
`)
	cases := []struct {
		tool string
		in   map[string]any
		want permission.Action
	}{
		{"edit", map[string]any{"path": "a.go"}, permission.Deny},
		{"bash", map[string]any{"command": "go test ./..."}, permission.Ask},
		{"bash", map[string]any{"command": "git status"}, permission.Allow},
		{"bash", map[string]any{"command": "git push origin"}, permission.Deny},
		{"mcp_github_create_issue", nil, permission.Deny},
		{"read", nil, permission.Allow},
	}

	for _, c := range cases {
		if got := p.Evaluate(c.tool, c.in).Action; got != c.want {
			t.Errorf("%s %v: got %s, want %s", c.tool, c.in, got, c.want)
		}
	}
}

func TestPathRules(t *testing.T) {
	p := policyFrom(t, `
edit:
  "*": allow
  "**/.env*": deny
  "secrets/**": deny
`)
	if got := p.Evaluate("edit", map[string]any{"path": "config/.env.local"}).Action; got != permission.Deny {
		t.Errorf(".env: got %s", got)
	}

	if got := p.Evaluate("edit", map[string]any{"file_path": "secrets/a/b.key"}).Action; got != permission.Deny {
		t.Errorf("secrets: got %s", got)
	}

	if got := p.Evaluate("edit", map[string]any{"path": "src/main.go"}).Action; got != permission.Allow {
		t.Errorf("src: got %s", got)
	}
}

func TestScalarPolicyAndErrors(t *testing.T) {
	if got := policyFrom(t, `deny`).Evaluate("anything", nil).Action; got != permission.Deny {
		t.Errorf("scalar deny: got %s", got)
	}

	var node yaml.Node

	_ = yaml.Unmarshal([]byte(`bash: maybe`), &node)

	_, err := permission.FromNode(&node, "x")
	if err == nil {
		t.Error("expected an error for an unknown action")
	}

	if permission.Ask.Unattended() != permission.Deny || permission.Allow.Unattended() != permission.Allow {
		t.Error("Unattended")
	}
}

func TestLegacyToolNames(t *testing.T) {
	for in, want := range map[string]string{
		"agent": "agent", "agent_result": "agent",
		"crush_agent_stop": "agent", "bash": "bash",
	} {
		if got := permission.ToolName(in); got != want {
			t.Errorf("ToolName(%q) = %q, want %q", in, got, want)
		}
	}

	if permission.ToolNames(nil) != nil {
		t.Error("ToolNames(nil) should stay nil")
	}
}

func TestLegacyAgentActionsAndIntersection(t *testing.T) {
	parent := permission.Policy{Rules: []permission.Rule{{Tool: "crush_agent_stop", Action: permission.Deny}}}
	child := permission.Policy{Rules: []permission.Rule{{Tool: "agent", Action: permission.Allow}}}

	policy := parent.Intersect(child).Intersect(child)
	for _, tc := range []struct {
		action string
		want   permission.Action
	}{{"stop", permission.Deny}, {"run", permission.Allow}, {"status", permission.Allow}, {"steer", permission.Allow}} {
		if got := policy.Evaluate("agent", map[string]any{"action": tc.action}).Action; got != tc.want {
			t.Errorf("%s: got %s, want %s", tc.action, got, tc.want)
		}
	}
}

func TestLegacyModeToolListsKeepActions(t *testing.T) {
	tests := []struct {
		allow, deny []string
		action      string
		want        permission.Action
	}{
		{[]string{"crush_agent_stop"}, nil, "stop", permission.Allow},
		{[]string{"crush_agent_stop"}, nil, "run", permission.Deny},
		{nil, []string{"crush_agent_stop"}, "stop", permission.Deny},
		{nil, []string{"crush_agent_stop"}, "run", permission.Allow},
		{[]string{"agent"}, []string{"crush_agent_stop"}, "stop", permission.Deny},
	}
	for _, tt := range tests {
		got := permission.ToolListPolicy(tt.allow, tt.deny).Evaluate("agent", map[string]any{"action": tt.action}).Action
		if got != tt.want {
			t.Errorf("allow %v deny %v action %s: got %s, want %s", tt.allow, tt.deny, tt.action, got, tt.want)
		}
	}
}
