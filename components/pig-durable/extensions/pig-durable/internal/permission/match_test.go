package permission

import (
	"slices"
	"testing"
)

func TestMatchSubject_OneGlobMatcherForPathsAndTools(t *testing.T) {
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

func TestMatchesTool_LegacyAgentToolNames(t *testing.T) {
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
	if d := allow.Evaluate("", toolAgent, map[string]any{"action": "stop"}); d.Action != Allow {
		t.Fatalf("allowed legacy stop = %+v; want allow", d)
	}

	if d := allow.Evaluate("", toolAgent, map[string]any{"action": runAction}); d.Action != Deny {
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
