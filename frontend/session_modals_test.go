package frontend

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestCoverPaintsOverTheSegmentsUnderIt(t *testing.T) {
	row := []segment{{column: 0, text: "abcdef"}, {column: 10, text: "xyz"}}

	got := cover(row, 2, "XY", 20)

	plain := map[int]string{}
	for _, seg := range got {
		plain[seg.column] = ansi.Strip(seg.text)
	}

	if plain[0] != "ab" || plain[2] != "XY" || plain[4] != "ef" || plain[10] != "xyz" {
		t.Errorf("cover = %v", plain)
	}
}

func TestCoverStopsAtTheScreenEdge(t *testing.T) {
	got := cover(nil, 8, "abcdef", 10)
	if text := ansi.Strip(got[len(got)-1].text); text != "ab" {
		t.Errorf("covered text = %q, want it cut at column 10", text)
	}
}
