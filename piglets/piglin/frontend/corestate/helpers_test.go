package corestate

import (
	"strings"
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/agents"
	"github.com/8-six/piglin/frontend/style"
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
	for _, want := range []string{"/src/app", "main", "merge", icon.Ahead.String() + "2", "?1"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q lacks %q", got, want)
		}
	}

	if w := ansi.StringWidth(Where(style.Palette{}, footer, live, 12)); w > 12 {
		t.Errorf("width = %d", w)
	}
}

func TestMeter_RoundsAsTheContextOverlay(t *testing.T) {
	for percent, want := range map[float64]string{0: "0%", 0.4: "<1%", 11.8: "12%"} {
		footer := fe.Footer{ContextUsage: fe.ContextUsage{ContextWindow: 200_000, Percent: percent}}
		if got := ansi.Strip(Meter(style.Palette{}, footer, Live{}, 0, false)); got != want+" 0/200k" {
			t.Errorf("meter = %q, want %s", got, want)
		}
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
}

func TestPad_SetsTheGap(t *testing.T) {
	if got := ansi.Strip(Pad("left", "right", 12)); got != "left   right" {
		t.Errorf("pad = %q", got)
	}
}
