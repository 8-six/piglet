package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/layout"
)

func TestBoxStatus_PutsPathBeforeGit(t *testing.T) {
	t.Parallel()

	s := session{rows: layout.Short}

	for _, tt := range []struct {
		width int
		foot  fe.Footer
		want  string
	}{
		{80, fe.Footer{Cwd: "/some/work", GitBranch: "main"}, "/some/work  main"},
		{40, fe.Footer{Cwd: "/a/very/long/work", GitBranch: "long-branch-name"}, "work  long-"},
	} {
		line := s.boxStatus(tt.foot, layout.Rect{W: tt.width}, false)
		if !strings.Contains(line, tt.want) || ansi.StringWidth(line) > tt.width {
			t.Errorf("%d = %q, want %q", tt.width, line, tt.want)
		}
	}
}

func TestBoxStatus_CountsAndContextWinOverTheLocation(t *testing.T) {
	s, _ := testSession(t)
	withWork(s)

	foot := fe.Footer{
		Model: "m", Cwd: "/a/long/path/to/some/work", ContextUsage: fe.ContextUsage{ContextWindow: 128_000},
		ExtensionStatuses: []string{"other status"},
	}

	for width, want := range map[int][]string{
		120: {"/a/long/path/to/some/work", "1 subagent running · 2 jobs · 1/3 to-dos", "other status · 0% 0/128k"},
		58:  {"/work · 1 agent · 2 jobs · 1/3", "0% 0/128k"},
		38:  {"1 agent · 2 jobs · 1/3", "0% 0/128k"},
	} {
		line := ansi.Strip(s.boxStatus(foot, layout.Rect{W: width}, false))
		for _, part := range want {
			if !strings.Contains(line, part) || ansi.StringWidth(line) != width-boxInset {
				t.Errorf("%d = %q, want %q", width, line, part)
			}
		}
	}
}
