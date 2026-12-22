package mode

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/8-six/piglin/extensions/pig-durable/internal/permission"
)

func TestBuiltins_Roles(t *testing.T) {
	t.Parallel()

	c, err := Load(nil, nil)
	if err != nil {
		t.Fatalf("Load(nil, nil) error = %v", err)
	}

	names := func(modes []Mode) []string {
		out := make([]string, 0, len(modes))
		for _, m := range modes {
			out = append(out, m.Name)
		}

		return out
	}

	if got, want := names(c.Primaries()), []string{"default", "explore", "plan"}; !slices.Equal(got, want) {
		t.Errorf("Primaries() = %v, want %v", got, want)
	}

	if got, want := names(c.Subagents()), []string{"default", "explore", "plan"}; !slices.Equal(got, want) {
		t.Errorf("Subagents() = %v, want %v", got, want)
	}

	for _, m := range c.All() {
		if m.Description == "" || m.Prompt == "" {
			t.Errorf("mode %s: empty description or prompt", m.Name)
		}
	}
}

func TestBuiltins_ExploreDeniesEditsAndShell(t *testing.T) {
	t.Parallel()

	c, err := Load(nil, nil)
	if err != nil {
		t.Fatalf("Load(nil, nil) error = %v", err)
	}

	explore, ok := c.Get("explore")
	if !ok {
		t.Fatal(`Get("explore") not found`)
	}

	for _, tool := range []string{"edit", "write", "bash"} {
		got := explore.Permission.Evaluate("", tool, map[string]any{"path": "main.go"}).Action
		if got != permission.Deny {
			t.Errorf("explore %s = %s, want deny", tool, got)
		}
	}

	if got := explore.Permission.Evaluate("", "read", map[string]any{"path": "main.go"}).Action; got != permission.Allow {
		t.Errorf("explore read = %s, want allow", got)
	}
}

func TestLoad_UserFileReplacesBuiltin(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	err := os.WriteFile(filepath.Join(dir, "explore.md"), []byte("---\nname: Explore\ndisable: true\n---\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	c, err := Load([]string{dir}, nil)
	if err != nil {
		t.Fatalf("Load(nil, nil) error = %v", err)
	}

	if _, ok := c.Get("explore"); ok {
		t.Error(`Get("explore") found a disabled mode`)
	}
}
