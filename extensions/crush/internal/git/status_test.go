package git

import "testing"

func TestParse(t *testing.T) {
	tests := []struct {
		name string
		out  string
		want Status
	}{
		{name: "clean", out: "# branch.oid abc\n# branch.head main\n", want: Status{}},
		{
			name: "everything",
			out: "# branch.head main\n# branch.upstream origin/main\n# branch.ab +2 -3\n# stash 4\n" +
				"1 M. N... 100644 100644 100644 a b f1\n" +
				"1 .M N... 100644 100644 100644 a b f2\n" +
				"1 MM N... 100644 100644 100644 a b f3\n" +
				"2 R. N... 100644 100644 100644 a b R100 new\told\n" +
				"u UU N... 100644 100644 100644 100644 a b c f4\n" +
				"? x\n? y\n! ignored\n",
			want: Status{Ahead: 2, Behind: 3, Stashes: 4, Conflicts: 1, Staged: 3, Unstaged: 2, Untracked: 2},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := Parse(tt.out); got != tt.want {
				t.Errorf("parse = %+v, want %+v", got, tt.want)
			}
		})
	}
}
