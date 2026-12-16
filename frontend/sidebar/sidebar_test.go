package sidebar

import (
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

func palette() style.Palette {
	return style.Palette{style.Primary: "#ff0000", style.Secondary: "#0000ff", style.FgBase: "#ffffff"}
}

func plain(lines []string) []string {
	out := make([]string, len(lines))
	for i, line := range lines {
		out[i] = ansi.Strip(line)
	}

	return out
}

func TestScrollbarQuietAtRest(t *testing.T) {
	var bar Sidebar

	now := time.Unix(100, 0)
	in := Input{Now: now, Live: Live{Skills: slices.Repeat([]Skill{{Name: "s"}}, 60)}}
	joined := func(lines []string) string { return strings.Join(lines, "") }

	bar.Render(palette(), in, 31, 30)
	bar.Scroll(5, now)

	in.Now = now.Add(time.Second)

	if !strings.Contains(joined(bar.Render(palette(), in, 31, 30)), style.ScrollbarTrack) {
		t.Error("track not shown right after scrolling")
	}

	in.Now = now.Add(scrollbarHold + time.Millisecond)

	lines := bar.Render(palette(), in, 31, 30)
	if strings.Contains(joined(lines), style.ScrollbarTrack) {
		t.Error("track still shown after the hold")
	}

	if !strings.Contains(joined(lines), style.ScrollbarThumb) {
		t.Error("resting thumb missing")
	}
}

func TestFocusedSidebarKeepsTheScrollbarVisible(t *testing.T) {
	var bar Sidebar

	now := time.Unix(100, 0)
	in := Input{Now: now, Live: Live{Skills: slices.Repeat([]Skill{{Name: "s"}}, 60)}}
	bar.Render(palette(), in, 31, 30)
	bar.Scroll(5, now)

	in.Focused = true
	in.Now = now.Add(scrollbarHold + time.Hour)

	if !strings.Contains(strings.Join(bar.Render(palette(), in, 31, 30), ""), style.ScrollbarTrack) {
		t.Error("focused sidebar hides the scrollbar after the hold")
	}

	in.Focused = false

	if strings.Contains(strings.Join(bar.Render(palette(), in, 31, 30), ""), style.ScrollbarTrack) {
		t.Error("unfocused sidebar keeps the scrollbar past the hold")
	}
}

func TestPageTopAndBottom(t *testing.T) {
	var bar Sidebar

	now := time.Unix(100, 0)
	in := Input{Now: now, Live: Live{Skills: slices.Repeat([]Skill{{Name: "s"}}, 60)}}
	bar.Render(palette(), in, 31, 30)

	bar.Page(1, now)

	if bar.offset != bar.view-1 {
		t.Errorf("page down offset = %d, want %d", bar.offset, bar.view-1)
	}

	bar.Bottom(now)

	if bar.offset != bar.total-bar.view {
		t.Errorf("bottom offset = %d, want %d", bar.offset, bar.total-bar.view)
	}

	bar.Top(now)

	if bar.offset != 0 {
		t.Errorf("top offset = %d, want 0", bar.offset)
	}
}

func TestScrollClampsAndKeepsLogo(t *testing.T) {
	var bar Sidebar

	in := Input{Live: Live{Skills: slices.Repeat([]Skill{{Name: "skill"}}, 50)}}
	first := plain(bar.Render(palette(), in, 31, 40))

	bar.Scroll(1000, time.Now())

	last := plain(bar.Render(palette(), in, 31, 40))
	if len(last) != 40 {
		t.Fatalf("rendered %d rows, want 40", len(last))
	}

	if !slices.Equal(first[:5], last[:5]) {
		t.Error("the logo scrolled")
	}

	if got := strings.TrimRight(last[39], " ┃│"); !strings.HasSuffix(got, "skill") {
		t.Errorf("last row = %q, want the final skill", got)
	}

	bar.Scroll(-5000, time.Now())

	in.Now = time.Now().Add(time.Hour)

	if again := plain(bar.Render(palette(), in, 31, 40)); !slices.Equal(first, again) {
		t.Error("scrolling back to the top does not restore the first view")
	}
}

func TestSectionToggleFoldsToTheHeader(t *testing.T) {
	var bar Sidebar

	live := Live{Skills: []Skill{{Name: "a"}, {Name: "b"}}, MCPs: []MCP{{Name: "fs", Tools: 2}}}
	in := Input{Now: time.Now(), Live: live}
	text := func() string { return strings.Join(plain(bar.Render(style.Palette{}, in, 32, 60)), "\n") }

	if got := text(); !strings.Contains(got, "▲ a") || !strings.Contains(got, "fs") {
		t.Fatalf("expanded sidebar lacks rows:\n%s", got)
	}

	bar.Toggle("Skills")

	got := text()
	if strings.Contains(got, "▲ a") || !strings.Contains(got, "Skills ─") || !strings.Contains(got, "fs") {
		t.Errorf("collapsed Skills should show its header only:\n%s", got)
	}

	if _, ok := bar.SkillAt(40); ok {
		t.Error("a collapsed Skills section still answers SkillAt")
	}

	bar.Toggle("Skills")

	if !strings.Contains(text(), "▲ b") {
		t.Error("toggling twice did not unfold the section")
	}
}

func TestUsageHeadersToggleDetails(t *testing.T) {
	var bar Sidebar

	in := Input{Now: time.Now(), Live: Live{Stats: &Stats{Speeds: []float64{5}, Avg: 4, CacheRead: 9, NewInput: 1}}}
	shown := func() string { return strings.Join(plain(bar.Render(palette(), in, 40, 60)), "\n") }

	if strings.Contains(shown(), "avg") {
		t.Fatal("details are open by default")
	}

	row, col := -1, 0

	for r, line := range plain(bar.Render(palette(), in, 40, 60)) {
		if at := strings.Index(line, "CACHE"); at >= 0 {
			row, col = r, at
		}
	}

	title, ok := bar.SectionAt(row, col)
	if !ok || title != "CACHE" {
		t.Fatalf("SectionAt = %q, %v, want CACHE", title, ok)
	}

	if speed, _ := bar.SectionAt(row, 0); speed != "SPEED" {
		t.Errorf("the left column is %q, want SPEED", speed)
	}

	bar.Toggle(title)

	if got := shown(); !strings.Contains(got, "read 9") || strings.Contains(got, "avg") {
		t.Errorf("CACHE did not open alone:\n%s", got)
	}
}

func TestDimSidebarRecedesAndNormalDoesNot(t *testing.T) {
	var bar Sidebar

	p := style.Palette{style.BgBase: "#000000", style.FgSubtle: "#ffffff", style.Separator: "#ffffff"}
	in := Input{Now: time.Now(), Footer: fe.Footer{GitBranch: "main"}}
	normal := strings.Join(bar.Render(p, in, 32, 60), "\n")

	in.Dim = true
	dim := strings.Join(bar.Render(p, in, 32, 60), "\n")

	if !strings.Contains(normal, "38;2;255;255;255") || strings.Contains(dim, "38;2;255;255;255") {
		t.Error("dim contrast does not move the text colours toward the background")
	}

	system := strings.Join(bar.Render(style.Palette{}, in, 32, 60), "\n")
	if !strings.Contains(system, "\x1b[2m") {
		t.Error("the system palette has no dim fallback")
	}
}

func TestResizeWhileScrolledClampsAndKeepsTheBarInside(t *testing.T) {
	var bar Sidebar

	skills := make([]Skill, 80)
	for i := range skills {
		skills[i] = Skill{Name: "skill-" + strconv.Itoa(i)}
	}

	in := Input{Now: time.Now(), Live: Live{Skills: skills}}

	for _, size := range []struct{ width, height int }{{40, 30}, {60, 45}, {48, 33}, {55, 90}, {40, 35}} {
		bar.Scroll(1000, time.Now())

		lines := bar.Render(style.Palette{}, in, size.width, size.height)

		if len(lines) != size.height {
			t.Fatalf("%dx%d drew %d rows", size.width, size.height, len(lines))
		}

		for i, line := range plain(lines) {
			if ansi.StringWidth(line) > size.width {
				t.Fatalf("%dx%d row %d is %d cells wide", size.width, size.height, i, ansi.StringWidth(line))
			}
		}

		if bar.offset > max(0, bar.total-bar.view) {
			t.Errorf("%dx%d: offset %d beyond %d", size.width, size.height, bar.offset, bar.total-bar.view)
		}
	}

	bar.Render(style.Palette{}, in, 40, 200) // taller than the content: nothing to scroll

	if bar.offset != 0 {
		t.Errorf("offset = %d after growing past the content, want 0", bar.offset)
	}
}

func TestToggleLeavesContextAlone(t *testing.T) {
	var bar Sidebar

	bar.Toggle(TitleContext)

	if len(bar.Collapsed()) != 0 || len(bar.open) != 0 {
		t.Errorf("CONTEXT folded: %v %v", bar.Collapsed(), bar.open)
	}
}

func TestResizePreservesBottomOfScrolledContent(t *testing.T) {
	var bar Sidebar

	skills := make([]Skill, 60)
	for i := range skills {
		skills[i] = Skill{Name: "skill-" + strconv.Itoa(i)}
	}

	in := Input{Now: time.Now(), Live: Live{Skills: skills}}
	bar.Render(style.Palette{}, in, 40, 40)
	bar.Scroll(1000, time.Now())

	for _, height := range []int{30, 45, 33, 44} {
		text := strings.Join(plain(bar.Render(style.Palette{}, in, 40, height)), "\n")
		if !strings.Contains(text, "skill-59") {
			t.Errorf("height %d lost the bottom row", height)
		}
	}
}
