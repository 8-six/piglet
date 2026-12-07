package style

import (
	"strings"
	"testing"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/styles"
)

func sampleTheme() *fe.Theme {
	return &fe.Theme{Name: "sample", Colors: map[string]string{
		"text": "#101010", "muted": "#202020", "accent": "#303030", "border": "#404040", "borderMuted": "#505050",
		"mdLink": "#606060", "cardBg": "#707070", "syntaxKeyword": "#ff0000",
	}}
}

func TestConfigUsesTheThemeColours(t *testing.T) {
	cfg := config(sampleTheme())

	tests := []struct {
		name string
		got  *string
		want string
	}{
		{"document text", cfg.Document.Color, "#101010"},
		{"heading", cfg.H2.Color, "#303030"},
		{"rule", cfg.HorizontalRule.Color, "#505050"},
		{"link", cfg.Link.Color, "#606060"},
		{"inline code background", cfg.Code.BackgroundColor, "#707070"},
	}

	for _, tt := range tests {
		if tt.got == nil || *tt.got != tt.want {
			t.Errorf("%s colour = %v, want %s", tt.name, tt.got, tt.want)
		}
	}
}

func TestConfigDrawsRulesAndQuotesWithGlyphs(t *testing.T) {
	cfg := config(sampleTheme())

	if want := "\n" + strings.Repeat(SectionSeparator, ruleWidth) + "\n"; cfg.HorizontalRule.Format != want {
		t.Errorf("rule = %q, want %q", cfg.HorizontalRule.Format, want)
	}

	if cfg.BlockQuote.IndentToken == nil || *cfg.BlockQuote.IndentToken != BorderThin+" " {
		t.Errorf("quote token = %v, want %q", cfg.BlockQuote.IndentToken, BorderThin+" ")
	}
}

func TestConfigWithoutThemeLeavesColoursToTheTerminal(t *testing.T) {
	cfg := config(nil)

	if cfg.Document.Color != nil || cfg.Code.BackgroundColor != nil {
		t.Errorf("colours set without a theme: %v %v", cfg.Document.Color, cfg.Code.BackgroundColor)
	}
}

func TestChromaThemeIsNamedAfterItsColours(t *testing.T) {
	red := sampleTheme()
	blue := sampleTheme()
	blue.Colors["syntaxKeyword"] = "#0000ff"

	first := chromaTheme(red, Resolve(red))
	if again := chromaTheme(red, Resolve(red)); again != first {
		t.Errorf("same theme registered as %q then %q", first, again)
	}

	if other := chromaTheme(blue, Resolve(blue)); other == first {
		t.Errorf("a changed keyword colour kept the style name %q", first)
	}

	if _, ok := styles.Registry[first]; !ok {
		t.Errorf("style %q is not registered", first)
	}
}

func TestRegisterStyleIsStablePerEntries(t *testing.T) {
	entries := chroma.StyleEntries{chroma.Keyword: "#123456"}

	first := registerStyle(entries)
	if second := registerStyle(entries); second != first {
		t.Errorf("name changed from %q to %q", first, second)
	}

	if other := registerStyle(chroma.StyleEntries{chroma.Keyword: "#654321"}); other == first {
		t.Errorf("different entries share the name %q", first)
	}
}

func TestTrimBlankKeepsInnerLines(t *testing.T) {
	if got, want := trimBlank("\n\nfirst\n\nsecond\n\n"), "first\n\nsecond"; got != want {
		t.Errorf("trimBlank = %q, want %q", got, want)
	}
}

func TestHexOfEmptyIsNil(t *testing.T) {
	if got := hexOf(""); got != nil {
		t.Errorf("hexOf(\"\") = %q, want nil", *got)
	}

	if got := hexOf("#abcdef"); got == nil || *got != "#abcdef" {
		t.Errorf("hexOf = %v", got)
	}
}
