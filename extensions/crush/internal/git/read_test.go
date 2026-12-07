package git

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestOperation(t *testing.T) {
	tests := []struct {
		marker, want string
	}{
		{"", ""},
		{"MERGE_HEAD", "merge"},
		{"rebase-merge", "rebase"},
		{"rebase-apply", "rebase"},
		{"CHERRY_PICK_HEAD", "cherry-pick"},
		{"REVERT_HEAD", "revert"},
		{"BISECT_LOG", "bisect"},
	}

	for _, tt := range tests {
		t.Run(tt.want+tt.marker, func(t *testing.T) {
			dir := t.TempDir()

			if tt.marker != "" {
				err := os.WriteFile(filepath.Join(dir, tt.marker), nil, 0o600)
				if err != nil {
					t.Fatal(err)
				}
			}

			if got := Operation(dir); got != tt.want {
				t.Errorf("operation = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadOutsideARepository(t *testing.T) {
	if got := Read(t.Context(), t.TempDir()); got != nil {
		t.Errorf("status outside a repository = %+v", got)
	}
}

func TestReadInARepository(t *testing.T) {
	_, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is not installed")
	}

	dir := t.TempDir()

	//nolint:gosec // dir is a test directory
	out, err := exec.CommandContext(t.Context(), "git", "-C", dir, "init", "-q").CombinedOutput()
	if err != nil {
		t.Skipf("git init: %v: %s", err, out)
	}

	err = os.WriteFile(filepath.Join(dir, "new.txt"), []byte("x"), 0o600)
	if err != nil {
		t.Fatal(err)
	}

	got := Read(t.Context(), dir)
	if got == nil || got.Untracked != 1 || got.State != "" {
		t.Errorf("status = %+v, want one untracked file and no operation", got)
	}
}
