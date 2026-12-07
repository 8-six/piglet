package sidebar

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"
)

func TestShortenPath(t *testing.T) {
	const home = "/home/me"

	tests := []struct {
		name, path string
		width      int
		want       string
	}{
		{name: "fits", path: home + "/Projects/pig", width: 30, want: "~/Projects/pig"},
		{name: "outside home fits", path: "/srv/www/site", width: 30, want: "/srv/www/site"},
		{name: "home itself", path: home, width: 5, want: "~"},
		{name: "a sibling of home is not home", path: "/home/meow/x/y", width: 30, want: "/home/meow/x/y"},
		{name: "left first", path: home + "/Projects/github/8-six/pig-crush", width: 29, want: "~/P/github/8-six/pig-crush"},
		{name: "two shortened", path: home + "/Projects/github/8-six/pig-crush", width: 24, want: "~/P/g/8-six/pig-crush"},
		{name: "all shortened", path: home + "/Projects/github/8-six/pig-crush", width: 17, want: "~/P/g/8/pig-crush"},
		{name: "hidden keeps its dot", path: home + "/.config/nvim/lua/plugins", width: 18, want: "~/.c/n/lua/plugins"},
		{name: "absolute", path: "/usr/local/share/applications", width: 22, want: "/u/l/s/applications"},
		{name: "ellipsis last", path: home + "/Projects/github/8-six/pig-crush", width: 10, want: "…pig-crush"},
		{name: "no room", path: home + "/x", width: 0, want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := ShortenPath(tt.path, home, tt.width)
			if got != tt.want || ansi.StringWidth(got) > tt.width {
				t.Errorf("ShortenPath(%q, %d) = %q, want %q", tt.path, tt.width, got, tt.want)
			}
		})
	}
}

func TestPathLinesShortenTheDirectory(t *testing.T) {
	lines := plain(pathLines(palette(), fe.Footer{Cwd: "/srv/a/very/long/path/to/project"}, nil, 20))
	got := lines[0]

	if ansi.StringWidth(got) > 20 || !strings.HasSuffix(got, "/project") || !strings.HasPrefix(got, "/s/") {
		t.Errorf("path = %q", got)
	}
}

func TestGitMarks(t *testing.T) {
	tests := []struct {
		name string
		git  *Git
		want string
	}{
		{name: "not a repository", git: nil, want: ""},
		{name: "clean", git: &Git{}, want: ""},
		{name: "only what is not zero", git: &Git{Ahead: 2, Untracked: 1}, want: "⇡2 ?1"},
		{
			name: "everything",
			git: &Git{
				State: "rebase", Behind: 1, Ahead: 2, Stashes: 3, Conflicts: 4, Staged: 5, Unstaged: 6, Untracked: 7,
			},
			want: "rebase ⇣1 ⇡2 *3 ~4 +5 !6 ?7",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := ansi.Strip(gitMarks(palette(), tt.git)); got != tt.want {
				t.Errorf("marks = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestBranchLineCarriesGitMarks(t *testing.T) {
	f := fe.Footer{Cwd: "~/w", GitBranch: "main"}

	got := plain(pathLines(palette(), f, &Git{Staged: 1, Unstaged: 2}, 40))
	if got[0] != "main +1 !2" {
		t.Errorf("branch line = %q", got[0])
	}
}

func TestShortenPathWideRunes(t *testing.T) {
	//nolint:gosmopolitan // wide runes are the point
	for _, path := range []string{"/home/用户/项目/代码/应用", "/home/🎉party/🎉🎉/deep/leaf", "/data/ア/イ/ウ/エ"} {
		for width := 2; width <= 40; width++ {
			if got := ShortenPath(path, "", width); ansi.StringWidth(got) > width {
				t.Fatalf("ShortenPath(%q, %d) = %q is %d cells", path, width, got, ansi.StringWidth(got))
			}
		}
	}
}

func TestInitialKeepsGraphemes(t *testing.T) {
	//nolint:gosmopolitan // wide runes are the point
	for dir, want := range map[string]string{"projects": "p", ".config": ".c", "👨‍👩‍👧home": "👨‍👩‍👧", "用户": "用", ".": "."} {
		if got := initial(dir); got != want {
			t.Errorf("initial(%q) = %q, want %q", dir, got, want)
		}
	}
}
