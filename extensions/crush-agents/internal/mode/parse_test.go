package mode_test

import (
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/mode"
	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
)

const reviewer = `---
description: Reviews diffs
mode: all

model: anthropic/claude-sonnet-5-5
thinking: high

tools: [read, grep, bash]
max_turns: 12
worktree: true

permission:
  bash:
    "*": deny
    "git diff*": allow
---
You review code.
`

func TestParseMode(t *testing.T) {
	t.Run("fields", testParseFields)
}

func testParseFields(t *testing.T) {
	m, err := mode.Parse("/x/reviewer.md", []byte(reviewer))
	if err != nil {
		t.Fatal(err)
	}

	if m.Name != "reviewer" || m.Role != mode.RoleAll || m.Model != "anthropic/claude-sonnet-5-5" || m.Thinking != "high" {
		t.Fatalf("unexpected mode: %+v", m)
	}

	if len(m.Tools) != 3 || m.MaxTurns != 12 || m.Worktree == nil || !*m.Worktree || m.Prompt != "You review code." {
		t.Fatalf("unexpected mode: %+v", m)
	}

	checkParsePermissions(t, m)
}

func checkParsePermissions(t *testing.T, m mode.Mode) {
	t.Helper()

	if !m.Primary() || !m.Subagent() {
		t.Error("mode all should be primary and subagent")
	}

	if got := m.Permission.Evaluate("bash", map[string]any{"command": "git diff HEAD"}).Action; got != permission.Allow {
		t.Errorf("git diff: %s", got)
	}

	if got := m.Permission.Evaluate("bash", map[string]any{"command": "make"}).Action; got != permission.Deny {
		t.Errorf("make: %s", got)
	}
}

func TestParseVariants(t *testing.T) {
	data := "---\nname: Alpha\neffort: low\ntools:\n  write: false\n  edit: false\n---\nbody"
	m, err := mode.Parse("/x/a.md", []byte(data))

	if err != nil || m.Name != "Alpha" || m.Thinking != "low" || m.Tools != nil ||
		len(m.DisallowedTools) != 2 || m.Role != mode.RoleSubagent {
		t.Fatalf("%+v %v", m, err)
	}

	m, _ = mode.Parse("/x/b.md", []byte("no frontmatter"))
	if m.Name != "b" || m.Prompt != "no frontmatter" {
		t.Fatalf("%+v", m)
	}

	m, _ = mode.Parse("/x/c.md", []byte("---\ntools: none\n---\n"))
	if m.Tools == nil || len(m.Tools) != 0 {
		t.Fatalf("tools none: %+v", m.Tools)
	}

	_, err = mode.Parse("/x/d.md", []byte("---\nmode: boss\n---\n"))
	if err == nil {
		t.Error("expected an error for an unknown mode")
	}
}

func TestParseInvalidAndDefaults(t *testing.T) {
	for _, data := range []string{"---\nmode: [\n---\n", "---\nprompt_mode: invalid\n---\n", "---\nmode: invalid\n---\n"} {
		_, err := mode.Parse("x.md", []byte(data))
		if err == nil {
			t.Errorf("accepted %q", data)
		}
	}

	m, err := mode.Parse("/tmp/default.md", nil)
	if err != nil || m.Name != "default" || m.Role != mode.RoleSubagent || m.PromptMode != mode.PromptAppend {
		t.Fatalf("defaults: %+v %v", m, err)
	}
}
