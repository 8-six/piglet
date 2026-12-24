package frontend

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

func TestNodes_ApplyKeepsOneEntryPerID(t *testing.T) {
	var n nodes

	for _, op := range []fe.Op{
		{Kind: fe.Insert, ID: "a"},
		{Kind: fe.Insert, ID: "b", Index: 5},
		{Kind: fe.Update, ID: "c", Index: -1},
		{Kind: fe.Insert, ID: "a", Index: 2},
		{Kind: fe.Remove, ID: "b"},
		{Kind: fe.Remove, ID: "x"},
	} {
		n.apply(op)
	}

	if len(n) != 2 || n[0].id != "c" || n[1].id != "a" {
		t.Errorf("nodes = %+v", n)
	}
}

func TestCover_CutsWhatLiesUnder(t *testing.T) {
	got := cover([]segment{{column: 0, text: "abcdef"}, {column: 8, text: "z"}}, 2, "XY", 20)

	all := make([]string, 0, len(got))

	for _, seg := range got {
		all = append(all, ansi.Strip(seg.text))
	}

	if strings.Join(all, ",") != "ab,ef,z,XY" {
		t.Errorf("segments = %q", all)
	}

	if rows := joinRows([][]segment{{{column: 2, text: "q"}}}); rows[0] != "\x1b[2K\x1b[3Gq" {
		t.Errorf("row = %q", rows[0])
	}
}

func TestCompose_DrawsChatEditorAndPopup(t *testing.T) {
	s, _ := testSession(t)
	withEditor(s, "/mo")
	withCompletion(s, "/mo", 0, fe.SelectorItem{ID: "0", Label: "model"})

	screen := ansi.Strip(strings.Join(s.compose(), "\n"))
	for _, want := range []string{"/mo", "model", style.FrameTopLeft, "mode default"} {
		if !strings.Contains(screen, want) {
			t.Errorf("screen lacks %q", want)
		}
	}
}
