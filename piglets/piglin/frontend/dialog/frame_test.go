package dialog

import (
	"slices"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"

	"github.com/8-six/piglin/frontend/style"
)

func TestPlace_Anchors(t *testing.T) {
	area := Area{X: 2, W: 20, Rows: 10}

	for anchor, want := range map[string][2]int{
		"": {7, 2}, "top-left": {2, 0}, "bottom-right": {12, 6}, "top-center": {7, 0},
	} {
		if x, y := Place(anchor, area, 10, 4); x != want[0] || y != want[1] {
			t.Errorf("%q = %d,%d", anchor, x, y)
		}
	}
}

func TestSizes_PadViewAndScrollInfo(t *testing.T) {
	if PadTo("abc", 2) != "a…" || PadTo("a", 3) != "a  " || PadTo("ab", 2) != "ab" {
		t.Error("PadTo is wrong")
	}

	if w, h := Size(Area{W: 200, Rows: 50}); w != MaxWidth || h != 40 {
		t.Errorf("size = %d,%d", w, h)
	}

	if FitView(100, 14) != 9 || FitView(0, 14) != 1 {
		t.Error("FitView is wrong")
	}

	if ScrollInfo(style.Palette{}, 0, 10, 5) != "" || ScrollInfo(style.Palette{}, 10, 10, 40) != "11-20 of 40" {
		t.Error("scroll info is wrong")
	}
}

func TestOverlay_FramesWhatCapturesInput(t *testing.T) {
	area := Area{W: 60, Rows: 20}
	lines := []string{"Title", "", "a longer body row"}

	for _, o := range []fe.Overlay{{Lines: lines, Fullscreen: true}, {Lines: lines, NonCapturing: true, Width: 10}} {
		if got := Overlay(style.Palette{}, style.Adopter{}, o, area); !slices.Equal(got.Lines, lines) {
			t.Errorf("unframed = %q", got.Lines)
		}
	}

	framed := Overlay(style.Palette{}, style.Adopter{}, fe.Overlay{Lines: lines}, area)
	if got := screen(framed); !strings.Contains(got, "╭─ Title ") || !slices.Equal(framed.Source, []int{1, 2}) {
		t.Errorf("framed = %v\n%s", framed.Source, got)
	}

	docked := Docked(style.Adopter{}, fe.Overlay{Lines: lines}, 30)
	if len(docked.Lines) != len(docked.Source) || strings.Contains(strings.Join(docked.Lines, ""), "Title") {
		t.Errorf("docked = %q", docked.Lines)
	}
}

func TestLiftedTitle_NeedsABlankRowUnderAShortLine(t *testing.T) {
	for _, lines := range [][]string{{"t"}, {"", ""}, {"t", "x"}, {strings.Repeat("x", maxLiftedTitle+1), ""}} {
		if _, ok := LiftedTitle(lines); ok {
			t.Errorf("%q has a title", lines)
		}
	}
}

func TestFit_WrapsProseAndCutsRules(t *testing.T) {
	got, source := Fit([]string{"ok", "  one two three", "head ╱╱╱╱╱╱╱╱"}, 9)

	if len(got) != len(source) || !slices.Equal(source, []int{0, 1, 1, 1, 2}) || !strings.HasPrefix(got[3], "  ") {
		t.Errorf("fit = %q from %v", got, source)
	}

	if same, src := Fit([]string{"a"}, 5); src != nil || len(same) != 1 {
		t.Errorf("fitting lines changed: %q", same)
	}
}
