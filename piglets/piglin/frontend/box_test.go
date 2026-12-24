package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/agents"
	"github.com/8-six/piglin/frontend/dialog"
	"github.com/8-six/piglin/frontend/layout"
	"github.com/8-six/piglin/frontend/modelpicker"
	"github.com/8-six/piglin/frontend/style"
)

func TestBox_ControlsHitVisibleLabelsAtNarrowWidth(t *testing.T) {
	t.Parallel()

	s := session{rows: layout.Short - 1}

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

	if ansi.StringWidth(line) != area.W {
		t.Fatalf("the lower border does not fit its area: %q", line)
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

	if got := s.hot.At(area.Y, area.Right()-boxLabelCol); got != "" {
		t.Errorf("the padding has a target: %q", got)
	}
}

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

func TestBoxControls_DropWholePartsAndNeverCutTheMode(t *testing.T) {
	foot := fe.Footer{
		Provider: "p", Model: "opus", ThinkingLevel: "medium", ContextUsage: fe.ContextUsage{ContextWindow: 128_000},
	}

	for _, tt := range []struct {
		rows, width int
		want        string
	}{
		{40, 80, "p/opus · Medium"},
		{40, 30, "p/opus"},
		{15, 80, "p/opus · Medium · 0% 0/128k"},
		{15, 42, "p/opus · 0% 0/128k"},
		{15, 27, "0%"},
	} {
		s, _ := testSession(t)
		s.rows = tt.rows

		line := ansi.Strip(s.boxControls(foot, layout.Rect{W: tt.width}, false))
		if !strings.HasPrefix(line, "╰─ mode default ") || !strings.HasSuffix(line, "─ "+tt.want+" ─╯") ||
			ansi.StringWidth(line) != tt.width {
			t.Errorf("%dx%d = %q, want %q", tt.width, tt.rows, line, tt.want)
		}
	}
}

func TestBoxTop_KeepsTheKeysWhenNarrow(t *testing.T) {
	s, _ := testSession(t)
	s.waitHints = []dialog.Hint{
		{Key: "pgup/pgdn", Desc: "scroll"},
		{Key: "1-4", Desc: "answer"},
		{Key: "enter", Desc: "select"},
		{Key: "esc", Desc: "no"},
	}

	got := ansi.Strip(s.boxTop(58, "Edit file"))
	if !strings.HasPrefix(got, "╭─ Edit file ─") || !strings.Contains(got, "1-4 answer · esc no") ||
		strings.Contains(got, style.Ellipsis) {
		t.Errorf("border = %q", got)
	}
}

func TestEdgeToken_TellsWhereEnterSendsTheText(t *testing.T) {
	s, _ := testSession(t)

	if got := s.edgeToken(); got != style.BorderStrong {
		t.Errorf("default mode = %v, want the edge of an overlay", got)
	}

	s.live.state.Agents = &agents.Data{Mode: "plan"}

	if got := s.edgeToken(); got != style.Accent {
		t.Errorf("plan = %v", got)
	}

	withEditor(s, "!ls")

	if got := s.edgeToken(); got != style.Warning {
		t.Errorf("shell = %v", got)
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
