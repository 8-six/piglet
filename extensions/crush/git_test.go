package crush

import (
	"os"
	"path/filepath"
	"testing"
)

func TestParseGitStatus(t *testing.T) {
	tests := []struct {
		name string
		out  string
		want gitStatus
	}{
		{name: "clean", out: "# branch.oid abc\n# branch.head main\n", want: gitStatus{}},
		{
			name: "everything",
			out: "# branch.head main\n# branch.upstream origin/main\n# branch.ab +2 -3\n# stash 4\n" +
				"1 M. N... 100644 100644 100644 a b f1\n" +
				"1 .M N... 100644 100644 100644 a b f2\n" +
				"1 MM N... 100644 100644 100644 a b f3\n" +
				"2 R. N... 100644 100644 100644 a b R100 new\told\n" +
				"u UU N... 100644 100644 100644 100644 a b c f4\n" +
				"? x\n? y\n! ignored\n",
			want: gitStatus{Ahead: 2, Behind: 3, Stashes: 4, Conflicts: 1, Staged: 3, Unstaged: 2, Untracked: 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := parseGitStatus(tt.out); got != tt.want {
				t.Errorf("parse = %+v, want %+v", got, tt.want)
			}
		})
	}
}

func TestGitOperation(t *testing.T) {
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

			if got := gitOperation(dir); got != tt.want {
				t.Errorf("operation = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestReadGitOutsideARepository(t *testing.T) {
	if got := readGit(t.Context(), t.TempDir()); got != nil {
		t.Errorf("status outside a repository = %+v", got)
	}
}
