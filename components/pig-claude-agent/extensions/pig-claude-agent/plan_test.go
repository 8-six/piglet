package pigclaudeagent

import (
	"testing"

	"github.com/8-six/truffle/extensions/pig-claude-agent/internal/config"
)

func TestPlanCache_ConfiguredPlanIsNeverAsked(t *testing.T) {
	c := newPlanCache(nil, true)
	if _, ok := c.forDir("/x"); ok {
		t.Error("a configured plan was replaced")
	}
}

func TestPlanCache_RemembersEachDirectory(t *testing.T) {
	plan, missing := "max", "/nonexistent/claude"
	c := newPlanCache(&config.ProviderConfig{Plan: &plan, PathToClaudeCodeExecutable: &missing}, false)

	if got, ok := c.forDir(""); !ok || got != "max" {
		t.Errorf("startup = %q, %v", got, ok)
	}

	c.plans["/acct"] = "team"

	if got, _ := c.forDir("/acct"); got != "team" {
		t.Errorf("cached = %q", got)
	}

	if got, ok := c.forDir("/other"); !ok || got != "" {
		t.Errorf("undetectable = %q, %v", got, ok)
	}

	if _, ok := c.plans["/other"]; !ok {
		t.Error("the answer was not cached")
	}
}
