package primary_test

import (
	"reflect"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/primary"
)

func TestSelectTools(t *testing.T) {
	all := []string{"read", "edit", "write", "bash", "grep", "todo", "mcp_github_search"}
	base := []string{"read", "edit", "write", "bash"}

	cases := []struct {
		allow, deny, want []string
	}{
		{nil, nil, base},
		{nil, []string{"edit", "write"}, []string{"read", "bash"}},
		{[]string{"read", "grep", "mcp_*"}, nil, []string{"read", "grep", "mcp_github_search"}},
		{[]string{"*"}, []string{"mcp_*", "BASH"}, []string{"read", "edit", "write", "grep", "todo"}},
		{[]string{}, nil, []string{}},
	}

	for _, c := range cases {
		if got := primary.SelectTools(all, base, c.allow, c.deny); !reflect.DeepEqual(got, c.want) {
			t.Errorf("allow %v deny %v: got %v, want %v", c.allow, c.deny, got, c.want)
		}
	}
}

func TestCycle(t *testing.T) {
	primaries := []mode.Mode{{Name: "plan"}, {Name: "review"}}

	cases := map[string]string{
		"default": "plan",
		"PLAN":    "review",
		"review":  "default",
		"gone":    "default",
	}

	for current, want := range cases {
		if got := primary.Cycle(primaries, current); got != want {
			t.Errorf("after %q: got %s, want %s", current, got, want)
		}
	}

	if got := primary.Cycle(nil, "default"); got != "default" {
		t.Errorf("no primaries: got %s", got)
	}
}

func TestNoModeLeavesSystemPrompt(t *testing.T) {
	var c primary.Controller

	if got := c.SystemPrompt("base"); got != "" {
		t.Errorf("got %q", got)
	}

	if c.CurrentName() != primary.Default {
		t.Errorf("current = %s", c.CurrentName())
	}
}
