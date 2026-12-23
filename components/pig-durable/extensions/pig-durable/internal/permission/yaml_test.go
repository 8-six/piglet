package permission

import (
	"testing"

	"gopkg.in/yaml.v3"
)

func TestFromNode_MatchesJSONPatternSemantics(t *testing.T) {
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
		modeDecision := modePolicy.Evaluate("", tc.tool, tc.input)
		baseDecision := base.BasePolicy().Evaluate("", tc.tool, tc.input)

		if modeDecision.Action != tc.want || baseDecision.Action != tc.want {
			t.Fatalf("%s: mode=%+v base=%+v; want %s", tc.tool, modeDecision, baseDecision, tc.want)
		}

		if modeDecision.Rule.Reason != baseDecision.Rule.Reason {
			t.Fatalf("%s: reason mode=%q base=%q", tc.tool, modeDecision.Rule.Reason, baseDecision.Rule.Reason)
		}
	}
}

func TestFromNode_ScalarAndErrors(t *testing.T) {
	var scalar struct {
		Permission yaml.Node `yaml:"permission"`
	}

	err := yaml.Unmarshal([]byte("permission: deny\n"), &scalar)
	if err != nil {
		t.Fatal(err)
	}

	p, err := FromNode(&scalar.Permission, "mode")
	if err != nil || p.Evaluate("", toolRead, nil).Action != Deny {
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
