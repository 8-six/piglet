package style

import (
	"strings"
	"testing"
)

func TestPalette_PaintsOnlyKnownTokens(t *testing.T) {
	p := Palette{Accent: "#000000", Border: "#646464", BgBase: "#000000", Text: "#c8c8c8"}
	empty := Palette{}

	for name, tt := range map[string][2]string{
		"fg":          {p.Fg(Accent, "x"), "\x1b[38;2;0;0;0mx\x1b[39m"},
		"plain":       {empty.Fg(Accent, "x"), "x"},
		"bg":          {p.Bg(Border, "x"), "\x1b[48;2;100;100;100mx\x1b[49m"},
		"reverse":     {empty.Fill(SelBg, SelFg, "x"), "\x1b[7mx\x1b[27m"},
		"mix":         {p.Mix(Accent, Border, 50, "x"), "\x1b[38;2;50;50;50mx\x1b[39m"},
		"no gradient": {empty.Gradient(Accent, Border, "x"), "x"},
		"hover":       {empty.FgHover(Text, "x"), "x"},
		"dim track":   {empty.Track("x"), "\x1b[2mx\x1b[22m"},
	} {
		if tt[0] != tt[1] {
			t.Errorf("%s = %q, want %q", name, tt[0], tt[1])
		}
	}

	if got := p.Gradient(Accent, Border, "a b"); !strings.Contains(got, "38;2;100;100;100mb") {
		t.Errorf("gradient = %q", got)
	}
}

func TestPalette_RecedeFadesTowardsTheBackground(t *testing.T) {
	p := Palette{BgBase: "#000000", Text: "#646464", Chip: "#111111", Error: "bad"}

	got := p.Recede()
	if got[Text] != "#464646" || got[Chip] != "#111111" || got[Error] != "bad" || p[Text] != "#646464" {
		t.Errorf("recede = %v", got)
	}

	if dim := (Palette{}).Recede(); dim.Fg(Text, "x") != "\x1b[2mx\x1b[22m" || dim.Fg(Chip, "x") != "x" {
		t.Errorf("without a background = %v", dim)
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
