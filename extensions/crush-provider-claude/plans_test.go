package crushproviderclaude

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-provider-claude/internal/config"
)

// fakeClaude writes a claude that answers `auth status --json` with a plan per CLAUDE_CONFIG_DIR and counts its runs.
func fakeClaude(t *testing.T) (exe, counter string) {
	t.Helper()

	dir := t.TempDir()
	exe, counter = filepath.Join(dir, "claude"), filepath.Join(dir, "runs")
	script := "#!/bin/sh\necho run >> " + counter + "\n" +
		"if [ \"$CLAUDE_CONFIG_DIR\" = /work ]; then echo '{\"subscriptionType\":\"team\"}'; " +
		"else echo '{\"subscriptionType\":\"max\"}'; fi\n"

	//nolint:gosec // G306: the CLI's own file mode stays, so Claude Code can read it
	err := os.WriteFile(exe, []byte(script), 0o700)
	if err != nil {
		t.Fatal(err)
	}

	return exe, counter
}

func runs(t *testing.T, counter string) int {
	t.Helper()

	//nolint:gosec // G304: the path comes from the session or the caller, not from untrusted input
	data, err := os.ReadFile(counter)
	if os.IsNotExist(err) {
		return 0
	}

	if err != nil {
		t.Fatal(err)
	}

	return strings.Count(string(data), "run")
}

func TestPlanCacheIsOffWhenThePlanIsConfigured(t *testing.T) {
	if c := newPlanCache(&config.ProviderConfig{}, true); c != nil {
		t.Fatalf("cache = %+v, want nil", c)
	}

	var c *planCache
	if plan, ok := c.forDir("/work"); ok || plan != "" {
		t.Errorf("a nil cache answered %q, %t", plan, ok)
	}
}

func TestPlanCacheDetectsEachProfileOnce(t *testing.T) {
	exe, counter := fakeClaude(t)
	t.Setenv("CLAUDE_CONFIG_DIR", "")

	plan := "pro"
	c := newPlanCache(&config.ProviderConfig{PathToClaudeCodeExecutable: &exe, Plan: &plan}, false)

	if got, ok := c.forDir(""); !ok || got != "pro" || runs(t, counter) != 0 {
		t.Errorf("own directory: %q, %t, %d runs; want the plan from load without a run", got, ok, runs(t, counter))
	}

	for range 2 {
		if got, ok := c.forDir("/work"); !ok || got != "team" {
			t.Errorf("/work: %q, %t", got, ok)
		}
	}

	if n := runs(t, counter); n != 1 {
		t.Errorf("claude ran %d times for one profile asked twice", n)
	}
}

func TestPlanCacheDoesNotRetryAFailedDetection(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "no-claude")
	c := newPlanCache(&config.ProviderConfig{PathToClaudeCodeExecutable: &missing}, false)

	for range 2 {
		if got, ok := c.forDir("/work"); !ok || got != "" {
			t.Errorf("failed detection: %q, %t, want an unknown plan", got, ok)
		}
	}

	if len(c.plans) != 1 {
		t.Errorf("plans = %v, want the failure remembered", c.plans)
	}
}
