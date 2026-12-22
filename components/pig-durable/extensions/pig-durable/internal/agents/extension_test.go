package agents

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-durable/internal/mode"
	"github.com/8-six/piglin/extensions/pig-durable/internal/permission"
	"github.com/8-six/piglin/extensions/pig-durable/internal/settings"
	"github.com/8-six/piglin/extensions/pig-durable/internal/subagent"
)

const (
	bashTool   = "bash"
	shellCmd   = "command"
	lsCmd      = "ls"
	writeTool  = "write"
	pathKey    = "path"
	ruleDeny   = "No writes"
	ruleReason = "Use trash"
)

func rule(tool string, action permission.Action, reason string) permission.Policy {
	return permission.Policy{Rules: []permission.Rule{{Tool: tool, Pattern: "", Action: action, Reason: reason}}}
}

func shellLS() map[string]any { return map[string]any{shellCmd: lsCmd} }

func blockReason(t *testing.T, res any) string {
	t.Helper()

	blocked, ok := res.(map[string]any)
	if !ok {
		t.Fatalf("result = %#v; want block map", res)
	}

	flag, isBool := blocked["block"].(bool)
	if !isBool || !flag {
		t.Fatalf("result = %#v; want block", res)
	}

	reason, _ := blocked["reason"].(string)

	return reason
}

func TestMainDecision_Precedence(t *testing.T) {
	bash := shellLS()
	baseAsk := permission.Config{Enabled: true, Policy: rule(bashTool, permission.Ask, "")}
	baseDeny := permission.Config{Enabled: true, Policy: rule(bashTool, permission.Deny, "")}
	baseAllow := permission.Config{Enabled: true}

	modeAllow := &mode.Mode{Permission: rule(bashTool, permission.Allow, "")}
	modeAsk := &mode.Mode{Permission: rule(bashTool, permission.Ask, "")}
	modeDeny := &mode.Mode{Permission: rule(bashTool, permission.Deny, "")}

	cases := []struct {
		name string
		base permission.Config
		m    *mode.Mode
		want permission.Action
	}{
		{name: "base only", base: baseAsk, want: permission.Ask},
		{name: "mode allow cannot loosen base ask", base: baseAsk, m: modeAllow, want: permission.Ask},
		{name: "mode ask tightens base allow", base: baseAllow, m: modeAsk, want: permission.Ask},
		{name: "mode allow cannot loosen base deny", base: baseDeny, m: modeAllow, want: permission.Deny},
		{name: "mode deny tightens base allow", base: baseAllow, m: modeDeny, want: permission.Deny},
		{
			name: "disabled base leaves mode", base: permission.Config{Policy: rule(bashTool, permission.Deny, "")},
			m: modeAsk, want: permission.Ask,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if d := mainDecision(tc.base, tc.m, "", bashTool, bash); d.Action != tc.want {
				t.Fatalf("decision = %+v; want %s", d, tc.want)
			}
		})
	}

	toolList := &mode.Mode{ToolPolicy: permission.ToolListPolicy([]string{"read"}, nil)}
	if d := mainDecision(baseAllow, toolList, "", "agent", map[string]any{"action": "run"}); d.Action != permission.Deny {
		t.Fatalf("mode tool list = %+v; want deny", d)
	}
}

func TestMainDecision_Yolo(t *testing.T) {
	bash := shellLS()
	base := permission.Config{
		Enabled: true, Yolo: true,
		Policy: permission.Policy{Rules: []permission.Rule{
			{Tool: bashTool, Action: permission.Ask},
			{Tool: writeTool, Action: permission.Deny},
		}},
	}

	if d := mainDecision(base, nil, "", bashTool, bash); d.Action != permission.Allow {
		t.Fatalf("yolo ask = %+v; want allow", d)
	}

	if d := mainDecision(base, nil, "", writeTool, map[string]any{pathKey: "a.txt"}); d.Action != permission.Deny {
		t.Fatalf("yolo deny = %+v; want deny", d)
	}

	modeAsk := &mode.Mode{Permission: rule(bashTool, permission.Ask, "")}
	if d := mainDecision(base, modeAsk, "", bashTool, bash); d.Action != permission.Allow {
		t.Fatalf("yolo final ask after mode = %+v; want allow", d)
	}

	disabled := base
	disabled.Enabled = false

	if d := mainDecision(disabled, modeAsk, "", bashTool, bash); d.Action != permission.Ask {
		t.Fatalf("disabled base yolo = %+v; want mode ask", d)
	}
}

func TestCheckChild_UnattendedAskAndDepth(t *testing.T) {
	a := &agents{settings: settings.Settings{Subagents: settings.Subagents{MaxDepth: 0}}}
	ask := &subagent.Handoff{Depth: 1, Policy: rule(bashTool, permission.Ask, "")}
	reason := blockReason(t, a.checkChild("", ask, bashTool, shellLS()))

	if !strings.Contains(reason, "needs the user's approval") || !strings.Contains(reason, bashTool) {
		t.Fatalf("child ask reason = %q", reason)
	}

	deny := &subagent.Handoff{Depth: 1, Policy: rule(writeTool, permission.Deny, ruleDeny)}

	reason = blockReason(t, a.checkChild("", deny, writeTool, map[string]any{pathKey: "a.txt"}))
	if !strings.Contains(reason, ruleDeny) {
		t.Fatalf("child deny reason = %q; want rule reason", reason)
	}

	reason = blockReason(t, a.checkChild("", ask, subagent.ToolAgent, map[string]any{"action": "run"}))
	if !strings.Contains(reason, "maxDepth") {
		t.Fatalf("child depth reason = %q; want depth block", reason)
	}

	allowed := &subagent.Handoff{Depth: 1, Policy: rule(bashTool, permission.Allow, "")}
	if res := a.checkChild("", allowed, bashTool, shellLS()); res != nil {
		t.Fatalf("allowed child call = %#v; want nil", res)
	}
}

func TestGrant_KeyedByToolAndSubject(t *testing.T) {
	a := &agents{}
	status := permission.Grants(bashTool, permission.Decision{Subject: "git status"})
	a.grant("session-1", status)

	if !a.granted("session-1", status) {
		t.Fatal("granted status should be remembered")
	}

	if a.granted("session-2", status) {
		t.Fatal("grant must not cross sessions")
	}

	if a.granted("session-1", permission.Grants(bashTool, permission.Decision{Subject: lsCmd})) {
		t.Fatal("grant must be keyed by subject")
	}

	if a.granted("session-1", permission.Grants(writeTool, permission.Decision{Subject: "git status"})) {
		t.Fatal("grant must be keyed by tool")
	}
}

func TestDenyReason_AndRuleText(t *testing.T) {
	withReason := permission.Decision{
		Action: permission.Deny,
		Rule:   &permission.Rule{Tool: bashTool, Pattern: "rm *", Reason: ruleReason},
	}
	if got := denyReason(bashTool, withReason); !strings.Contains(got, ruleReason) {
		t.Fatalf("denyReason = %q; want rule reason", got)
	}

	noReason := permission.Decision{Action: permission.Deny, Rule: &permission.Rule{Tool: bashTool, Pattern: "rm *"}}
	if got := denyReason(bashTool, noReason); !strings.Contains(got, "bash rm *") {
		t.Fatalf("denyReason = %q; want rule text", got)
	}

	if got := ruleText(permission.Decision{}); got != "*" {
		t.Fatalf("ruleText(nil) = %q; want *", got)
	}

	if got := ruleText(noReason); got != "bash rm *" {
		t.Fatalf("ruleText = %q; want bash rm *", got)
	}
}

func TestPermissionSettingsPage_Fields(t *testing.T) {
	page := permissionSettingsPage("/tmp/agent/pig-agents/permissions.json")

	if page.ID != "pig-agents-permissions" || page.Title != "Permissions" || page.Order != permissionTabOrder {
		t.Fatalf("page = %+v", page)
	}

	if len(page.Groups) != 1 || len(page.Groups[0].Fields) != 3 {
		t.Fatalf("groups = %+v; want three permission fields", page.Groups)
	}

	wants := []string{"/tmp/agent/pig-agents/permissions.json", "allow, ask or deny", "docs/ref/permissions.md"}
	for _, want := range wants {
		if !strings.Contains(page.Note, want) {
			t.Fatalf("note = %q; missing %q", page.Note, want)
		}
	}

	agentsPage := settingsPage("/tmp/agent/pig-agents/agents.json")
	if strings.Contains(agentsPage.Note, "Permission rules") {
		t.Fatalf("agents page note still mentions permission rules: %q", agentsPage.Note)
	}
}
