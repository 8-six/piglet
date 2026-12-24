package style

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
)

func TestPalette_PaintsOnlyKnownTokens(t *testing.T) {
	p := Palette{Accent: "#000000", Border: "#646464", Base: "#000000", Text: "#c8c8c8"}
	empty := Palette{}

	for name, tt := range map[string][2]string{
		"fg":      {p.Fg(Accent, "x"), "\x1b[38;2;0;0;0mx\x1b[39m"},
		"plain":   {empty.Fg(Accent, "x"), "x"},
		"bg":      {p.Bg(Border, "x"), "\x1b[48;2;100;100;100mx\x1b[49m"},
		"reverse": {empty.Fill(Selected, Text, "x"), "\x1b[7mx\x1b[27m"},
		"mix":     {p.Mix(Accent, Border, 50, "x"), "\x1b[38;2;50;50;50mx\x1b[39m"},
		"hover":   {empty.Hovered(Text, "x"), "\x1b[1mx\x1b[22m"},
		"faint":   {Palette{TextMuted: faint}.Fg(TextMuted, "x"), "\x1b[2mx\x1b[22m"},
	} {
		if tt[0] != tt[1] {
			t.Errorf("%s = %q, want %q", name, tt[0], tt[1])
		}
	}
}

func TestPalette_FocusHasTheBar(t *testing.T) {
	p := Palette{Accent: "#010101", Selected: "#020202", Text: "#030303"}

	want := p.Panel(Selected, p.Fg(Accent, icon.Cursor.String())+p.Bold(Text, " a"), 5)
	if got := p.Focus(" a", 5); got != want {
		t.Errorf("Focus = %q, want %q", got, want)
	}

	if got := (Palette{}).Focus(" a", 5); got != icon.Cursor.String()+Reverse(" a  ") {
		t.Errorf("without colours = %q", got)
	}
}

func TestParseHex_NeedsSixDigits(t *testing.T) {
	if rgb, ok := parseHex("#0aFf10"); !ok || rgb != [3]int{10, 255, 16} {
		t.Errorf("rgb = %v, %v", rgb, ok)
	}

	for _, hex := range []string{"", "#fff", "0aff10a", "#0aff1g"} {
		if rgb, ok := parseHex(hex); ok {
			t.Errorf("%q = %v", hex, rgb)
		}
	}
}
