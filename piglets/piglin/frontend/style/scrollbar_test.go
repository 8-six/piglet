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

	if (Scrollbar{Total: 5, View: 10}).Visible() || (Scrollbar{Total: 5, View: 10}).Cells(Palette{}) != nil {
		t.Error("a list that fits has a scrollbar")
	}
}

func TestScrollbar_CellsShowThumbAndTrack(t *testing.T) {
	b := Scrollbar{Total: 20, View: 10, Track: 4}

	want := strings.Repeat(ScrollbarThumb, 2) + strings.Repeat(ScrollbarTrack, 2)
	if got := strings.Join(b.Cells(Palette{}), ""); got != want {
		t.Errorf("cells = %q, want %q", got, want)
	}

	if got := ansi.Strip(b.Append("ab", 4, "|")); got != "ab  |" {
		t.Errorf("append = %q", got)
	}
}

func TestSparkline_PadsAndKeepsTheNewest(t *testing.T) {
	if got := ansi.Strip(Sparkline(Palette{}, []float64{1, 2}, 4)); got != "  ▅█" {
		t.Errorf("padded = %q", got)
	}

	if got := ansi.Strip(Sparkline(Palette{}, []float64{9, 0, 0}, 2)); got != "▁▁" {
		t.Errorf("cut = %q", got)
	}
}
