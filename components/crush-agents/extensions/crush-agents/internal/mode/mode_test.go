package mode

import (
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
)

func TestBuiltinsRoles(t *testing.T) {
	t.Parallel()

	c, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	names := func(modes []Mode) []string {
		out := make([]string, 0, len(modes))
		for _, m := range modes {
			out = append(out, m.Name)
		}

		return out
	}

	if got, want := names(c.Primaries()), []string{"investigate", "orchestrate", "plan"}; !slices.Equal(got, want) {
		t.Errorf("Primaries() = %v, want %v", got, want)
	}

	if got, want := names(c.Subagents()), []string{"explore", "general", "research", "review"}; !slices.Equal(got, want) {
		t.Errorf("Subagents() = %v, want %v", got, want)
	}

	for _, m := range c.All() {
		if m.Description == "" || m.Prompt == "" {
			t.Errorf("mode %s: empty description or prompt", m.Name)
		}
	}
}

func TestReviewAllowsOnlyReadOnlyGit(t *testing.T) {
	t.Parallel()

	c, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	review, ok := c.Get("review")
	if !ok {
		t.Fatal(`Get("review") not found`)
	}

	cases := []struct {
		command string
		want    permission.Action
	}{
		{command: "git diff", want: permission.Allow},
		{command: "git diff main...HEAD -- src/", want: permission.Allow},
		{command: "git log --oneline -5", want: permission.Allow},
		{command: "git show HEAD:go.mod", want: permission.Allow},
		{command: "git status --short", want: permission.Allow},
		{command: "git blame -L 10,20 main.go", want: permission.Allow},
		{command: "git diff --output=patch.diff", want: permission.Deny},
		{command: "git diff && rm -rf build", want: permission.Deny},
		{command: "git checkout main", want: permission.Deny},
		{command: "go test ./...", want: permission.Deny},
		{command: `bash -c "git diff; touch x"`, want: permission.Deny},
	}

	for _, tc := range cases {
		got := review.Permission.Evaluate("bash", map[string]any{"command": tc.command}).Action
		if got != tc.want {
			t.Errorf("review bash %q = %s, want %s", tc.command, got, tc.want)
		}
	}

	if !slices.Equal(review.Tools, []string{"read", "grep", "find", "ls", "bash"}) {
		t.Errorf("review tools = %v", review.Tools)
	}
}

func TestResearchDeniesEdits(t *testing.T) {
	t.Parallel()

	c, err := Load()
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	research, ok := c.Get("research")
	if !ok {
		t.Fatal(`Get("research") not found`)
	}

	for _, tool := range []string{"edit", "write"} {
		got := research.Permission.Evaluate(tool, map[string]any{"path": "main.go"}).Action
		if got != permission.Deny {
			t.Errorf("research %s = %s, want deny", tool, got)
		}
	}

	if got := research.Permission.Evaluate("read", map[string]any{"path": "main.go"}).Action; got != permission.Allow {
		t.Errorf("research read = %s, want allow", got)
	}
}

func TestUserFileReplacesBuiltin(t *testing.T) {
	t.Parallel()

	dir := t.TempDir()

	err := os.WriteFile(filepath.Join(dir, "review.md"), []byte("---\nname: Review\ndisable: true\n---\n"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load() error = %v", err)
	}

	if _, ok := c.Get("review"); ok {
		t.Error(`Get("review") found a disabled mode`)
	}
}
