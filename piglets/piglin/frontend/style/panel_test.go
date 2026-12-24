package style

import "testing"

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
