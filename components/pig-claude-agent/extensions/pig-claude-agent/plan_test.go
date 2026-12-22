package pigclaudeagent

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/8-six/piglin/extensions/pig-claude-agent/internal/config"
)

// fakeClaude is a claude CLI that reports plan.
func fakeClaude(t *testing.T, plan string) *config.ProviderConfig {
	t.Helper()

	path := filepath.Join(t.TempDir(), "claude")
	script := "#!/bin/sh\necho '{\"subscriptionType\":\"" + plan + "\"}'\n"

	err := os.WriteFile(path, []byte(script), 0o700) //nolint:gosec // the test runs it
	if err != nil {
		t.Fatal(err)
	}

	return &config.ProviderConfig{PathToClaudeCodeExecutable: &path}
}

func TestPlanCache_ANilCacheIsOff(t *testing.T) {
	var c *planCache
	if _, ok := c.forDir("/x"); ok {
		t.Error("a configured plan was replaced")
	}
}

func TestPlanCache_StoresWhatClaudeReports(t *testing.T) {
	path := filepath.Join(t.TempDir(), "sub", "plans.json")
	c := newPlanCache(fakeClaude(t, "max"), path)

	if got, ok := c.forDir(""); !ok || got != "max" {
		t.Errorf("plan = %q, %v", got, ok)
	}

	if got := c.stored()[""]; got != "max" {
		t.Errorf("stored = %q", got)
	}
}

func TestPlanCache_UsesTheStoredPlanAndChecksItInTheBackground(t *testing.T) {
	path := filepath.Join(t.TempDir(), "plans.json")
	newPlanCache(nil, path).store("/acct", "team")

	c := newPlanCache(fakeClaude(t, "pro"), path)
	if got, _ := c.forDir("/acct"); got != "team" {
		t.Errorf("plan = %q, want the stored one", got)
	}

	c.refresh.Wait()

	if got := c.stored()["/acct"]; got != "pro" {
		t.Errorf("stored after the check = %q", got)
	}
}

func TestPlanCache_AFailedDetectionWaitsOnlyOnce(t *testing.T) {
	missing := "/nonexistent/claude"
	path := filepath.Join(t.TempDir(), "plans.json")
	c := newPlanCache(&config.ProviderConfig{PathToClaudeCodeExecutable: &missing}, path)

	plan, err := c.lookup("")
	if plan != "" || err == nil {
		t.Errorf("lookup = %q, %v", plan, err)
	}

	if stored, ok := c.stored()[""]; !ok || stored != "" {
		t.Errorf("stored = %v; want an unknown plan", c.stored())
	}

	next := newPlanCache(c.provider, path)

	plan, err = next.lookup("")
	next.refresh.Wait()

	if plan != "" || err != nil {
		t.Errorf("next lookup = %q, %v; want no wait", plan, err)
	}
}
