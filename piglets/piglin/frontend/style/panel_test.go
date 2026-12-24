package style

import (
	"testing"

	"github.com/charmbracelet/x/ansi"
)

const plain = "abc"

func TestPalette_FadedPaintsOneColour(t *testing.T) {
	t.Parallel()

	p := Palette{TextDisabled: "#404040"}

	if got, want := p.Faded(plain), p.Fg(TextDisabled, plain); got != want {
		t.Errorf("Faded = %q, want %q", got, want)
	}
}

func TestPalette_PanelHasNoHoles(t *testing.T) {
	t.Parallel()

	const on = "\x1b[48;2;1;1;1m"

	p := Palette{Surface: "#010101", Hover: "#020202"}

	for row, want := range map[string]string{
		plain:                  on + plain + "  " + bandOff,
		"a\x1b[0mb":            on + "a\x1b[0m" + on + "b   " + bandOff,
		p.Bg(Hover, "a") + "b": on + "\x1b[48;2;2;2;2ma" + bandOff + on + "b   " + bandOff,
		"longer than that":     on + "longe" + bandOff,
	} {
		if got := p.Panel(Surface, row, 5); got != want {
			t.Errorf("Panel(%q) = %q, want %q", row, got, want)
		}
	}

	if got := (Palette{}).Panel(Surface, plain, 5); got != plain+"  " {
		t.Errorf("without colours = %q", got)
	}
}

func TestPalette_BandPaintsARowOfThePanelsWidth(t *testing.T) {
	t.Parallel()

	p := Palette{Surface: "#010101"}

	// Only a sequence that ends the background brings the panel's back: not a colour with a 0 or 49 in it, nor one
	// that sets another background after the reset.
	for _, row := range []string{plain, "a\x1b[mb", "a\x1b[38;2;0;49;0mb\x1b[39m", "a\x1b[38;5;49mb", "a\x1b[0;48;5;0mb"} {
		if got, want := p.Band(Surface, row), p.Panel(Surface, row, ansi.StringWidth(row)); got != want {
			t.Errorf("Band(%q) = %q, want %q", row, got, want)
		}
	}

	const on = "\x1b[48;2;1;1;1m"

	if got, want := p.Band(Surface, "a\x1b[38;5;49mb\x1b[mc"), on+"a\x1b[38;5;49mb\x1b[m"+on+"c"+bandOff; got != want {
		t.Errorf("Band = %q, want %q", got, want)
	}
}
