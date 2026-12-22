package livefile

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/agents"
	"github.com/8-six/truffle/frontend/style"
)

const home = "/home/u"

func TestShortCwd_UsesTildeAndShortensParents(t *testing.T) {
	for _, tt := range []struct {
		path  string
		width int
		want  string
	}{
		{home, 40, "~"},
		{home + "/code/app", 40, "~/code/app"},
		{home + "x/app", 40, "/home/ux/app"},
		{home + "/projects/group/app", 12, "~/p/group/app"},
	} {
		got := shortCwd(tt.path, home, tt.width)
		if tt.width >= ansi.StringWidth(tt.want) && got != tt.want {
			t.Errorf("shortCwd(%q, %d) = %q, want %q", tt.path, tt.width, got, tt.want)
		}

		if ansi.StringWidth(got) > tt.width {
			t.Errorf("%q is wider than %d", got, tt.width)
		}
	}
}

func TestWhere_ShowsBranchAndGitCountsWithinWidth(t *testing.T) {
	footer := fe.Footer{Cwd: "/src/app", GitBranch: "main"}
	live := Live{Git: &Git{State: "merge", Ahead: 2, Untracked: 1}}

	got := ansi.Strip(Where(style.Palette{}, footer, live, 60))
	for _, want := range []string{"/src/app", "main", "merge", style.GitAhead + "2", "?1"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}

	if w := ansi.StringWidth(Where(style.Palette{}, footer, live, 12)); w > 12 {
		t.Errorf("width = %d", w)
	}
}

func TestMeter_AddsTheStreamingGuess(t *testing.T) {
	footer := fe.Footer{ContextUsage: fe.ContextUsage{Tokens: 100_000, ContextWindow: 200_000, Percent: 50}}
	live := Live{Streaming: &Streaming{Out: 20_000, Guess: true}}

	got := ansi.Strip(Meter(style.Palette{}, footer, live, 0, true))
	if got != "ctx ~60% ~120k/200k" {
		t.Errorf("meter = %q", got)
	}

	if Meter(style.Palette{}, fe.Footer{}, live, 4, true) != "" {
		t.Error("an unknown window has a meter")
	}

	if percent, _, _ := contextFigures(fe.ContextUsage{Unknown: true}, false); percent != dash {
		t.Errorf("unknown = %q", percent)
	}
}

func TestCounts_ModeTodosAndRuns(t *testing.T) {
	if Mode(Live{}) != DefaultMode || Mode(Live{Agents: &agents.Data{Mode: "plan"}}) != "plan" {
		t.Error("mode is wrong")
	}

	tasks := []Task{{Content: "a", Status: "completed"}, {Content: "b", Status: "in_progress", ActiveForm: "Doing b"}}
	if TodoCount(Live{}) != "" || TodoCount(Live{Tasks: tasks}) != "1/2 to-dos" || RunningCount(Live{}) != "" {
		t.Error("counts are wrong")
	}

	rows := TodoRows(style.Palette{}, tasks, 30)
	if len(rows) != 2 || !strings.Contains(ansi.Strip(rows[1]), "Doing b") {
		t.Errorf("rows = %v", rows)
	}
}

func TestRow_DropsWhatDoesNotFit(t *testing.T) {
	r := row{icon: "*", title: "title", desc: "desc", extra: "extra", hot: true}

	if got := ansi.Strip(r.render(style.Palette{}, 40)); got != "* title desc extra" {
		t.Errorf("wide = %q", got)
	}

	if got := ansi.Strip(r.render(style.Palette{}, 6)); strings.Contains(got, "extra") || ansi.StringWidth(got) > 6 {
		t.Errorf("narrow = %q", got)
	}

	if got := ansi.Strip(Pad("left", "right", 12)); got != "left   right" {
		t.Errorf("pad = %q", got)
	}
}
