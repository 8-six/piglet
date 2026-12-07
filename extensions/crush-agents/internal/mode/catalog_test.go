package mode_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
)

func TestLoadOrderAndOverrides(t *testing.T) {
	global, project := t.TempDir(), t.TempDir()
	must := func(dir, name, body string) {
		err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o600)
		if err != nil {
			t.Fatal(err)
		}
	}

	must(global, "reviewer.md", reviewer)
	must(project, "reviewer.md", "---\ndescription: project wins\nmode: subagent\n---\n")
	must(project, "plan.md", "---\nenabled: false\n---\n")
	must(project, "broken.md", "---\nmode: [\n---\n")

	c, err := mode.Load(global, project, filepath.Join(project, "missing"))
	if err == nil {
		t.Error("broken file should be reported")
	}

	if r, ok := c.Get("REVIEWER"); !ok || r.Description != "project wins" {
		t.Fatalf("override: %+v", r)
	}

	if _, ok := c.Get("plan"); ok {
		t.Error("disabled built-in still listed")
	}

	if len(c.Primaries()) != 0 {
		t.Fatalf("primaries = %+v", c.Primaries())
	}

	if len(c.Subagents()) != 3 {
		t.Fatalf("subagents = %+v", c.Subagents())
	}
}
