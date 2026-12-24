package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/style"
)

func TestBox_ControlsHitVisibleLabelsAtNarrowWidth(t *testing.T) {
	t.Parallel()

	var s session

	s.live.state.Models = &modelpicker.List{Available: []modelpicker.Model{
		{Provider: "provider", ID: "long-model", Name: "Long model display name", ProviderName: "Long provider display name"},
	}}
	foot := fe.Footer{
		Provider: "provider", Model: "long-model", ThinkingLevel: "medium",
		ContextUsage: fe.ContextUsage{ContextWindow: 128_000},
	}
	area := layout.Rect{X: 4, Y: 8, W: 44, H: 5}
	line := s.boxControls(foot, area, true)
	context := hotID(kindContext, contextTarget)

	if ansi.StringWidth(line) != area.W-boxInset {
		t.Fatalf("the status row does not fit its area: %q", line)
	}

	for _, check := range []struct{ label, target string }{
		{"mode default", modePick},
		{"long-model", modelpicker.PickModel},
		{"0%", context},
	} {
		at := strings.Index(line, check.label)
		if at < 0 {
			t.Fatalf("missing %q in %q", check.label, line)
		}

		col := area.X + ansi.StringWidth(line[:at])
		if got := s.hot.At(area.Y, col); got != check.target {
			t.Errorf("target at %q = %q, want %q", check.label, got, check.target)
		}
	}

	if got := s.hot.At(area.Y, area.Right()-boxInset); got != "" {
		t.Errorf("the padding has a target: %q", got)
	}
}

func TestBox_HeadingPutsPathBeforeGit(t *testing.T) {
	t.Parallel()

	const width = 80

	var s session

	line := s.boxHeading(fe.Footer{Cwd: "/some/work", GitBranch: "main"}, width, "")

	if !strings.Contains(line, "/some/work  main") || ansi.StringWidth(line) > width {
		t.Errorf("expected the path and the Git branch over the composer, got %q", line)
	}
}

func TestBox_HeadingKeepsPathAtNarrowWidth(t *testing.T) {
	t.Parallel()

	var s session

	line := s.boxHeading(fe.Footer{Cwd: "/a/very/long/work", GitBranch: "long-branch-name"}, 40, "")
	if !strings.Contains(line, "work  long-") {
		t.Errorf("expected the path to stay before Git at 40 columns, got %q", line)
	}
}

func TestBoxControls_DropWholePartsAndNeverCutTheMode(t *testing.T) {
	s, _ := testSession(t)
	foot := fe.Footer{
		Provider: "p", Model: "opus", ThinkingLevel: "medium", ContextUsage: fe.ContextUsage{ContextWindow: 128_000},
	}

	for width, want := range map[int]string{
		80: "p/opus · Medium · 0% 0/128k", 42: "p/opus · 0% 0/128k", 37: "opus · 0% 0/128k",
		24: "0%",
	} {
		line := ansi.Strip(s.boxControls(foot, layout.Rect{W: width}, false))
		if !strings.Contains(line, "mode default ") || !strings.HasSuffix(line, want) ||
			ansi.StringWidth(line) != width-boxInset {
			t.Errorf("%d = %q, want %q", width, line, want)
		}
	}
}

func TestBox_CountsAndKeysWinOverNamesWhenNarrow(t *testing.T) {
	s, _ := testSession(t)
	withWork(s)

	foot := fe.Footer{Model: "a-model-with-a-long-name", Provider: "some-provider", Cwd: "/a/long/path/to/some/work"}

	got := ansi.Strip(s.boxControls(foot, layout.Rect{W: 58}, false))
	if !strings.Contains(got, "1 agent · 2 jobs · 1/3") {
		t.Errorf("border = %q", got)
	}

	s.waitHints = []dialog.Hint{
		{Key: "pgup/pgdn", Desc: "scroll"},
		{Key: "1-4", Desc: "answer"},
		{Key: "enter", Desc: "select"},
		{Key: "esc", Desc: "no"},
	}

	got = ansi.Strip(s.boxHeading(foot, 58, "Edit file"))
	if !strings.Contains(got, "1-4 answer · esc no") || strings.Contains(got, style.Ellipsis) {
		t.Errorf("border = %q", got)
	}
}

func TestShellText_NamesWhereTheTextGoes(t *testing.T) {
	for text, want := range map[string]string{
		"hello": "", "!ls": "bash", " !!ls": "bash, not shown to the agent", "say !": "",
	} {
		s, _ := testSession(t)
		s.dock.apply(fe.Op{Kind: fe.Insert, ID: "editor", Node: fe.Editor{Text: text}})

		line := ansi.Strip(s.boxControls(fe.Footer{}, layout.Rect{W: 80}, false))
		if got := s.shellText(); got != want || want != "" && !strings.Contains(line, want+" ") {
			t.Errorf("%q = %q in %q", text, got, line)
		}
	}
}

func TestPrompts_LeaveAFormOfPiGAlone(t *testing.T) {
	s, _ := testSession(t)
	s.dock.apply(fe.Op{Kind: fe.Insert, ID: "form", Node: fe.Lines{Lines: []string{"Report a bug"}}})

	drawn := 0

	s.prompts(boxGeo{composer: layout.Rect{W: 40, H: 3}}, func(layout.Rect, []string, bool) { drawn++ })

	if drawn != 0 {
		t.Errorf("%d rows have a prompt beside the form", drawn)
	}

	s.overlay.apply(fe.Op{Kind: fe.Insert, ID: "o", Node: fe.Overlay{Lines: []string{"x"}}})
	s.prompts(boxGeo{composer: layout.Rect{W: 40, H: 3}}, func(layout.Rect, []string, bool) { drawn++ })

	if drawn != 3 {
		t.Errorf("%d rows have a prompt under a dialog, want 3", drawn)
	}
}
