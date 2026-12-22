package pigbase24

import (
	"errors"
	"testing"
)

func TestParseHex_ReadsWithAndWithoutHash(t *testing.T) {
	t.Parallel()

	for _, text := range []string{"#ff8000", " ff8000 "} {
		c, err := parseHex(text)
		if err != nil || c.hex() != "#ff8000" {
			t.Errorf("parseHex(%q) = %v, %v", text, c.hex(), err)
		}
	}

	_, err := parseHex("#fff")
	if !errors.Is(err, errColour) {
		t.Errorf("a short colour: %v", err)
	}

	_, err = parseHex("zzzzzz")
	if err == nil {
		t.Error("letters outside hex must fail")
	}
}

func TestContrast_BlackOnWhiteIsTheMaximum(t *testing.T) {
	t.Parallel()

	black, white := rgb{}, rgb{1, 1, 1}
	if got := contrast(black, white); got < 20.9 || got > 21.1 || contrast(white, black) != got {
		t.Errorf("contrast = %v", got)
	}

	if got := mix(black, white, 0.5).hex(); got != "#808080" {
		t.Errorf("mix = %s", got)
	}
}

func TestEnsure_RaisesAColourUntilItReads(t *testing.T) {
	t.Parallel()

	black, white := rgb{}, rgb{1, 1, 1}
	if got := ensure(rgb{0.1, 0.1, 0.1}, black, white, textRatio); contrast(got, black) < textRatio {
		t.Errorf("ensure = %s", got.hex())
	}

	if got := ensure(white, black, white, textRatio); got != white {
		t.Errorf("a readable colour moved: %s", got.hex())
	}
}
