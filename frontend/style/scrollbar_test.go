package style

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestScrollbar_ThumbFollowsTheOffset(t *testing.T) {
	for offset, want := range map[int]int{0: 0, 90: 9, 500: 9, -1: 0} {
		start, size := Scrollbar{Total: 100, View: 10, Offset: offset}.Thumb()
		if start != want || size != 1 {
			t.Errorf("offset %d: %d, %d; want %d", offset, start, size, want)
		}
	}

	if (Scrollbar{Total: 5, View: 10}).Visible() || (Scrollbar{Total: 5, View: 10}).Cells(Palette{}, true) != nil {
		t.Error("a list that fits has a scrollbar")
	}
}

func TestScrollbar_CellsHideTheTrackAtRest(t *testing.T) {
	b := Scrollbar{Total: 20, View: 10, Track: 4}

	rest := ansi.Strip(strings.Join(b.Cells(Palette{}, false), ""))
	active := ansi.Strip(strings.Join(b.Cells(Palette{}, true), ""))

	if !strings.Contains(rest, ScrollbarThumb) || strings.Contains(rest, ScrollbarTrack) || ansi.StringWidth(rest) != 4 {
		t.Errorf("rest = %q", rest)
	}

	if !strings.Contains(active, ScrollbarTrack) {
		t.Errorf("active = %q", active)
	}

	if got := ansi.Strip(b.Append("ab", 4, "|")); got != "ab  |" {
		t.Errorf("append = %q", got)
	}
}

func TestSparkline_PadsAndKeepsTheNewest(t *testing.T) {
	if got := ansi.Strip(Sparkline(Palette{}, []float64{1, 2}, 4)); got != "░░▅█" {
		t.Errorf("padded = %q", got)
	}

	if got := ansi.Strip(Sparkline(Palette{}, []float64{9, 0, 0}, 2)); got != "▁▁" {
		t.Errorf("cut = %q", got)
	}

	if got := Swatch([]string{"#000000", "bad"}); ansi.Strip(got) != SwatchCell {
		t.Errorf("swatch = %q", got)
	}
}
