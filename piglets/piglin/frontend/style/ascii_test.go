package style

import (
	"testing"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"
)

func TestASCII_KeepsWidthsAndLetters(t *testing.T) {
	t.Parallel()

	for row, want := range map[string]string{
		"╭─ Título ─╮":            "+- Título -+",
		"\x1b[1m│\x1b[22m a · b…": "\x1b[1m|\x1b[22m a | b.",
		"█▌░ ⠋":                   "#|. *",
	} {
		if got := ASCII(row); got != want || ansi.StringWidth(got) != ansi.StringWidth(row) {
			t.Errorf("ASCII(%q) = %q, want %q", row, got, want)
		}
	}
}

func TestASCII_HasASignForEveryGlyphOfTheFrontend(t *testing.T) {
	t.Parallel()

	glyphs := FocusMarker + PreviousMarker + Times + Arrow + SectionSeparator + TabUnderline + Bullet + DetailSeparator +
		BorderThin + RoundTopLeft + RoundTopRight + RoundBottomLeft + RoundBottomRight + ScrollbarThumb + ScrollbarTrack +
		EmptyCell + Cell + Ellipsis + ArrowLeft

	for i := icon.Done; i <= icon.Unchecked; i++ {
		glyphs += i.String() //nolint:perfsprint // a short test
	}

	for _, r := range ASCII(glyphs) {
		if r > '~' {
			t.Errorf("%q has no ASCII sign", r)
		}
	}
}
