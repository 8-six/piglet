package pigbase24

import (
	"errors"
	"testing"
)

func flatScheme(bg, text string) scheme {
	palette := map[string]string{}
	for _, name := range slots {
		palette[name] = text
	}

	palette["base00"] = bg

	return scheme{Palette: palette}
}

func TestBuild_KeepsTextReadableOnAPoorScheme(t *testing.T) {
	t.Parallel()

	theme, err := build("poor", flatScheme("#101010", "#181818"))
	if err != nil {
		t.Fatal(err)
	}

	bg, err := parseHex("#101010")
	if err != nil {
		t.Fatal(err)
	}

	fg, err := parseHex(theme.Colors["text"])
	if err != nil || contrast(fg, bg) < textRatio {
		t.Fatalf("text %s does not read on the background: %v", theme.Colors["text"], err)
	}

	if !theme.Dark || theme.ID != Prefix+"poor" || theme.Name != "poor" || len(theme.Swatch) != 8 {
		t.Errorf("theme = %+v", theme)
	}
}

func TestBuild_NamesTheMissingSlot(t *testing.T) {
	t.Parallel()

	raw := flatScheme("#ffffff", "#000000")
	delete(raw.Palette, "base0A")

	_, err := build("x", raw)
	if !errors.Is(err, errColour) {
		t.Fatalf("err = %v", err)
	}
}
