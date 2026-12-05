package base24

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

// required is PiG's list of theme roles that a theme file must give (themes.md, "Find the color to change").
func required() []string {
	return strings.Fields(`accent border borderAccent borderMuted text muted dim success error warning selectedBg
	userMessageBg userMessageText customMessageBg customMessageText customMessageLabel thinkingText toolPendingBg
	toolSuccessBg toolErrorBg toolTitle toolOutput mdHeading mdLink mdLinkUrl mdCode mdCodeBlock mdCodeBlockBorder
	mdQuote mdQuoteBorder mdHr mdListBullet toolDiffAdded toolDiffRemoved toolDiffContext syntaxComment syntaxKeyword
	syntaxFunction syntaxVariable syntaxString syntaxNumber syntaxType syntaxOperator syntaxPunctuation thinkingOff
	thinkingMinimal thinkingLow thinkingMedium thinkingHigh thinkingXhigh bashMode`)
}

var hexColour = regexp.MustCompile(`^#[0-9a-f]{6}$`)

func TestEverySchemeBecomesAWholeTheme(t *testing.T) {
	themes, errs := Themes()
	if len(errs) > 0 {
		t.Fatalf("schemes skipped: %v", errs)
	}

	if len(themes) < 100 {
		t.Fatalf("only %d themes embedded", len(themes))
	}

	seen := map[string]bool{}

	for _, theme := range themes {
		if seen[theme.ID] {
			t.Errorf("duplicate id %s", theme.ID)
		}

		seen[theme.ID] = true

		if theme.Name == "" || strings.Contains(theme.ID, "/") {
			t.Errorf("%s: bad name %q or id", theme.ID, theme.Name)
		}

		checkWhole(t, theme)
	}
}

func checkWhole(t *testing.T, theme Theme) {
	t.Helper()

	for _, name := range required() {
		if theme.Colors[name] == "" {
			t.Errorf("%s: required role %s missing", theme.ID, name)
		}
	}

	for name, hex := range theme.Colors {
		if !hexColour.MatchString(hex) {
			t.Errorf("%s: %s = %q", theme.ID, name, hex)
		}
	}

	for _, name := range []string{"pageBg", "cardBg", "infoBg"} {
		if !hexColour.MatchString(theme.Export[name]) {
			t.Errorf("%s: export %s = %q", theme.ID, name, theme.Export[name])
		}
	}

	if len(theme.Swatch) != 8 {
		t.Errorf("%s: swatch has %d colours", theme.ID, len(theme.Swatch))
	}
}

func TestReadableColoursOnEveryTheme(t *testing.T) {
	themes, _ := Themes()

	for _, theme := range themes {
		bg, _ := parseHex(theme.Export["pageBg"])

		for _, name := range []string{"muted", "dim", "accent", "border", "success", "error", "warning", "mdLink"} {
			fg, _ := parseHex(theme.Colors[name])
			if got := contrast(fg, bg); got < 3 {
				t.Errorf("%s: %s on the page is %.2f:1, want 3:1", theme.ID, name, got)
			}
		}

		text, _ := parseHex(theme.Colors["text"])
		if got := contrast(text, bg); got < 4.5 {
			t.Errorf("%s: text on the page is %.2f:1, want 4.5:1", theme.ID, got)
		}

		card, _ := parseHex(theme.Export["cardBg"])
		if contrast(card, bg) < 1.02 {
			t.Errorf("%s: cardBg %s hides against the page %s", theme.ID, theme.Export["cardBg"], theme.Export["pageBg"])
		}
	}
}

func TestVariantDecidesAppearance(t *testing.T) {
	palette := map[string]string{}
	for _, name := range slots {
		palette[name] = "#808080"
	}

	palette["base00"], palette["base05"] = "#101010", "#e0e0e0"

	tests := []struct {
		name    string
		variant string
		dark    bool
	}{
		{"dark variant", "dark", true},
		{"light variant wins", "light", false},
		{"luminance when absent", "", true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			theme, err := build("x", scheme{Name: "X", Variant: tt.variant, Palette: palette})
			if err != nil || theme.Dark != tt.dark {
				t.Errorf("dark = %v, err = %v, want %v", theme.Dark, err, tt.dark)
			}
		})
	}
}

func TestWriteIsStableAndIndexed(t *testing.T) {
	themes, _ := Themes()
	dir := t.TempDir()

	paths, err := Write(dir, themes[:3])
	if err != nil || len(paths) != 3 {
		t.Fatalf("Write = %v, %v", paths, err)
	}

	info, err := os.Stat(paths[0])
	if err != nil {
		t.Fatal(err)
	}

	_, err = Write(dir, themes[:3])
	if err != nil {
		t.Fatal(err)
	}

	again, _ := os.Stat(paths[0])
	if !again.ModTime().Equal(info.ModTime()) {
		t.Error("an unchanged theme file was rewritten")
	}

	data, err := os.ReadFile(filepath.Join(dir, indexFile)) //nolint:gosec // a temp dir of this test
	if err != nil {
		t.Fatal(err)
	}

	var index map[string]Entry

	err = json.Unmarshal(data, &index)
	if err != nil || index[themes[0].ID].Name != themes[0].Name {
		t.Errorf("index = %v, err = %v", index, err)
	}
}

func TestEnsureRaisesContrast(t *testing.T) {
	bg, _ := parseHex("#1e1e2e")
	fg, _ := parseHex("#cdd6f4")
	dim, _ := parseHex("#45475a")

	if got := contrast(ensure(dim, bg, fg, 3), bg); got < 3 {
		t.Errorf("ensure gave %.2f:1", got)
	}
}

// TestExportThemes writes the themes into $PIG_CRUSH_THEMES for the frontend's tests (`just test` sets it).
func TestExportThemes(t *testing.T) {
	dir := os.Getenv("PIG_CRUSH_THEMES")
	if dir == "" {
		t.Skip("PIG_CRUSH_THEMES is not set")
	}

	themes, _ := Themes()

	_, err := Write(dir, themes)
	if err != nil {
		t.Fatal(err)
	}
}

func TestShortAuthor(t *testing.T) {
	tests := []struct{ name, in, want string }{
		{"link in parentheses", "FredHappyface (https://github.com/FredHappyface)", "FredHappyface"},
		{"bare github link", "https://github.com/catppuccin/catppuccin", "catppuccin"},
		{"plain name", "Chris Kempson", "Chris Kempson"},
		{"empty", "", ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := shortAuthor(tt.in); got != tt.want {
				t.Errorf("shortAuthor(%q) = %q, want %q", tt.in, got, tt.want)
			}
		})
	}
}
