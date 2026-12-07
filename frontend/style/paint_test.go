package style

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestFgHoverShiftsTowardBase(t *testing.T) {
	p := Palette{FgSubtle: "#000000", FgBase: "#646464"}

	if got, want := p.FgHover(FgSubtle, "x"), "\x1b[38;2;35;35;35mx\x1b[39m"; got != want {
		t.Errorf("FgHover = %q, want %q", got, want)
	}

	if got, want := (Palette{FgSubtle: "#000000"}).FgHover(FgSubtle, "x"), p.Fg(FgSubtle, "x"); got != want {
		t.Errorf("without fgBase FgHover = %q, want %q", got, want)
	}
}

func TestFillShowsWithAnEmptyPalette(t *testing.T) {
	palettes := map[string]Palette{
		"system theme": {},
		"dark theme":   {Primary: "#a798d7", OnPrimary: "#101010"},
	}

	for name, palette := range palettes {
		t.Run(name, func(t *testing.T) {
			got := palette.Fill(Primary, OnPrimary, "selected")
			if got == "selected" {
				t.Errorf("Fill left the row plain: %q", got)
			}

			if ansi.Strip(got) != "selected" {
				t.Errorf("Fill changed the text: %q", ansi.Strip(got))
			}
		})
	}

	if got := (Palette{}).Fill(Primary, OnPrimary, ""); got != "" {
		t.Errorf("Fill of nothing = %q", got)
	}
}

func TestFgPaintsTheTokenAndResetsForeground(t *testing.T) {
	p := Palette{Primary: "#0a141e"}

	if got, want := p.Fg(Primary, "x"), "\x1b[38;2;10;20;30mx\x1b[39m"; got != want {
		t.Errorf("Fg = %q, want %q", got, want)
	}

	if got := p.Fg(Primary, ""); got != "" {
		t.Errorf("Fg of nothing = %q", got)
	}

	if got := p.Fg(Success, "x"); got != "x" {
		t.Errorf("Fg of an unset token = %q, want it plain", got)
	}
}

func TestFgDimsReceivedTokensOfAColourlessPalette(t *testing.T) {
	p := Palette{}.Recede()

	if got, want := p.Fg(FgSubtle, "x"), "\x1b[2mx\x1b[22m"; got != want {
		t.Errorf("Fg = %q, want %q", got, want)
	}

	if got := p.Fg(Success, "x"); got != "x" {
		t.Errorf("a token that does not recede was dimmed: %q", got)
	}
}

func TestBgPaintsTheBackground(t *testing.T) {
	p := Palette{BgBase: "#010203"}

	if got, want := p.Bg(BgBase, "x"), "\x1b[48;2;1;2;3mx\x1b[49m"; got != want {
		t.Errorf("Bg = %q, want %q", got, want)
	}

	if got := p.Bg(Primary, "x"); got != "x" {
		t.Errorf("Bg of an unset token = %q", got)
	}
}

func TestFillPaintsTextOnTheBackground(t *testing.T) {
	p := Palette{Primary: "#010203", OnPrimary: "#040506"}

	if got, want := p.Fill(Primary, OnPrimary, "x"), "\x1b[48;2;1;2;3m\x1b[38;2;4;5;6mx\x1b[39m\x1b[49m"; got != want {
		t.Errorf("Fill = %q, want %q", got, want)
	}

	if got, want := (Palette{}).Fill(Primary, OnPrimary, "x"), "\x1b[7mx\x1b[27m"; got != want {
		t.Errorf("Fill without colours = %q, want reverse video %q", got, want)
	}
}

func TestBoldWrapsThePaint(t *testing.T) {
	p := Palette{Primary: "#010203"}

	if got, want := p.Bold(Primary, "x"), "\x1b[1m\x1b[38;2;1;2;3mx\x1b[39m\x1b[22m"; got != want {
		t.Errorf("Bold = %q, want %q", got, want)
	}
}

func TestGradientRampsFromOneTokenToTheOther(t *testing.T) {
	p := Palette{Primary: "#000000", Secondary: "#646464"}

	got := p.Gradient(Primary, Secondary, "a b")
	want := "\x1b[38;2;0;0;0ma \x1b[38;2;100;100;100mb\x1b[39m"

	if got != want {
		t.Errorf("Gradient = %q, want %q", got, want)
	}

	lone := Palette{Primary: "#000000"}

	if got, want := lone.Gradient(Primary, Secondary, "ab"), "\x1b[38;2;0;0;0mab\x1b[39m"; got != want {
		t.Errorf("without the second colour Gradient = %q, want %q", got, want)
	}
}

func TestMixMovesASharePercentOfTheWay(t *testing.T) {
	p := Palette{FgBase: "#000000", BgBase: "#c8c8c8"}

	tests := []struct {
		share int
		want  string
	}{
		{0, "\x1b[38;2;0;0;0mx\x1b[39m"},
		{25, "\x1b[38;2;50;50;50mx\x1b[39m"},
		{100, "\x1b[38;2;200;200;200mx\x1b[39m"},
		{500, "\x1b[38;2;200;200;200mx\x1b[39m"},
	}

	for _, tt := range tests {
		if got := p.Mix(FgBase, BgBase, tt.share, "x"); got != tt.want {
			t.Errorf("Mix %d%% = %q, want %q", tt.share, got, tt.want)
		}
	}

	if got, want := p.Mix(FgBase, Primary, 50, "x"), p.Fg(FgBase, "x"); got != want {
		t.Errorf("Mix without the target colour = %q, want %q", got, want)
	}
}

func TestRecedeMovesTextTokensTowardTheBackground(t *testing.T) {
	p := Palette{BgBase: "#000000", FgSubtle: "#c8c8c8", Success: "#c8c8c8", BgLeastVisible: "#c8c8c8"}.Recede()

	if got, want := p.Color(FgSubtle), "#5a5a5a"; got != want {
		t.Errorf("fgSubtle = %s, want %s (55%% toward the background)", got, want)
	}

	if got, want := p.Color(Success), "#8c8c8c"; got != want {
		t.Errorf("success = %s, want %s (30%% toward the background)", got, want)
	}

	if got := p.Color(BgLeastVisible); got != "#c8c8c8" {
		t.Errorf("a token that does not recede changed to %s", got)
	}
}

func TestTrackFallsBackToDim(t *testing.T) {
	if got, want := (Palette{Separator: "#010203"}).Track("░"), "\x1b[38;2;1;2;3m░\x1b[39m"; got != want {
		t.Errorf("Track = %q, want %q", got, want)
	}

	if got, want := (Palette{}).Track("░"), "\x1b[2m░\x1b[22m"; got != want {
		t.Errorf("Track without colours = %q, want %q", got, want)
	}

	if got := (Palette{}).Track(""); got != "" {
		t.Errorf("Track of nothing = %q", got)
	}
}

func TestSwatchPaintsOneCellPerParsedColour(t *testing.T) {
	got := Swatch([]string{"#010203", "nope", "#040506"})
	want := "\x1b[38;2;1;2;3m" + SwatchCell + "\x1b[39m\x1b[38;2;4;5;6m" + SwatchCell + "\x1b[39m"

	if got != want {
		t.Errorf("Swatch = %q, want %q", got, want)
	}
}

func TestStrongWrapsInBoldOnly(t *testing.T) {
	if got := Strong("x"); got != "\x1b[1mx\x1b[22m" {
		t.Errorf("Strong = %q", got)
	}
}
