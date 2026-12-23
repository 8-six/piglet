package style

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func contrast(a, b string) float64 {
	first, _ := parseHex(a)
	second, _ := parseHex(b)

	x, y := luminance(first), luminance(second)
	if x < y {
		x, y = y, x
	}

	return (x + 0.05) / (y + 0.05)
}

func TestPalette_TokenContrast(t *testing.T) {
	for _, tc := range []struct {
		token Token
		min   float64
	}{
		{Text, 4.5}, {TextMuted, 4.5}, {TextSubtle, 3.0},
	} {
		pair := tokenDefaults[tc.token]
		for i, name := range []string{"dark", "light"} {
			got := contrast(pair[i], tokenDefaults[BgBase][i])
			if got < tc.min {
				t.Errorf("%s %s contrast %.2f < %.2f", name, tc.token, got, tc.min)
			}
		}
	}
}

func TestTokens_NoRawColoursOutsideThemePackage(t *testing.T) {
	root, err := filepath.Abs("..")
	if err != nil {
		t.Fatal(err)
	}

	sgr := regexp.MustCompile(`\\x1b\[[0-9;]*m`)

	err = filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}

		if info.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return nil
		}

		rel, _ := filepath.Rel(root, path)
		if strings.HasPrefix(rel, "style"+string(filepath.Separator)) || rel == "style.go" {
			return nil
		}

		data, err := os.ReadFile(path) //nolint:gosec // test walks the module source
		if err != nil {
			return err
		}

		text := string(data)
		if strings.Contains(text, "lipgloss.Color(") || sgr.MatchString(text) {
			t.Errorf("%s contains a raw colour or ANSI style; use frontend/style", rel)
		}

		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestLimitToken_Thresholds(t *testing.T) {
	cases := []struct {
		percent float64
		want    Token
	}{{0, Accent}, {79.9, Accent}, {80, Warning}, {94.9, Warning}, {95, Error}, {100, Error}}
	for _, c := range cases {
		if got := LimitToken(c.percent); got != c.want {
			t.Errorf("LimitToken(%v) = %v, want %v", c.percent, got, c.want)
		}
	}
}

func TestTokens_EveryOneHasDarkAndLightValue(t *testing.T) {
	for token := range roles {
		pair, ok := tokenDefaults[token]
		if !ok || pair[0] == "" || pair[1] == "" {
			t.Errorf("token %s has no dark and light fallback: %v", token, pair)
		}
	}

	for token := range tokenDefaults {
		if _, ok := roles[token]; !ok {
			t.Errorf("tokenDefaults has %s with no theme role", token)
		}
	}
}

func TestResolve_PicksAppearance(t *testing.T) {
	dark := NewStyles(&fe.Theme{Dark: true}).Palette
	light := NewStyles(&fe.Theme{Dark: false}).Palette

	for token, pair := range tokenDefaults {
		if token == SelBg { // a tint of the accent, see tintSelection
			continue
		}

		if dark[token] != pair[0] {
			t.Errorf("dark %s = %s, want %s", token, dark[token], pair[0])
		}

		if light[token] != pair[1] {
			t.Errorf("light %s = %s, want %s", token, light[token], pair[1])
		}
	}
}

func TestPalette_SelectionBandAndBarsVisible(t *testing.T) {
	for i, name := range []string{"dark", "light"} {
		bg := tokenDefaults[BgBase][i]
		if got := contrast(tokenDefaults[SelBg][i], bg); got < 1.2 {
			t.Errorf("%s selection band contrast %.2f < 1.20", name, got)
		}

		track := tokenDefaults[Separator][i]
		for _, token := range []Token{Accent, Warning, Error} {
			if got := contrast(tokenDefaults[token][i], track); got < 1.2 {
				t.Errorf("%s %s bar contrast %.2f < 1.20", name, token, got)
			}
		}
	}
}

func TestTintSelection_IsReadableInBothAppearances(t *testing.T) {
	t.Parallel()

	const readable = 4.5

	for _, dark := range []bool{true, false} {
		p := NewStyles(&fe.Theme{Dark: dark}).Palette
		if got := contrast(p[SelFg], p[SelBg]); got < readable {
			t.Errorf("dark=%t: contrast of the selected row = %.2f", dark, got)
		}

		if p[SelBg] == p[BgBase] {
			t.Errorf("dark=%t: the selected row has no band", dark)
		}
	}
}

func TestReband_ReplacesTheBandOfTheTheme(t *testing.T) {
	t.Parallel()

	p := NewStyles(&fe.Theme{Dark: true}).Palette
	r, g, b := 0x3b, 0x37, 0x50
	row := fmt.Sprintf(" \x1b[48;2;%d;%d;%dm\x1b[38;2;1;2;3m→ a\x1b[39m\x1b[49m ", r, g, b)

	if got, want := p.Reband(row), " "+p.Fill(SelBg, SelFg, "→ a")+" "; got != want {
		t.Errorf("Reband = %q, want %q", got, want)
	}

	if got := p.Reband("plain"); got != "plain" {
		t.Errorf("Reband of a plain row = %q", got)
	}
}

func TestReband_ReversesTheFocusedRowWithoutColours(t *testing.T) {
	t.Parallel()

	for row, want := range map[string]string{
		" \x1b[48;2;1;2;3m\x1b[38;2;4;5;6m→ a \x1b[39m\x1b[49m ": " \x1b[7m→ a \x1b[27m ",
		"\x1b[48;2;1;2;3mcode\x1b[49m":                           "\x1b[48;2;1;2;3mcode\x1b[49m",
		"→ plain":                                                "→ plain",
	} {
		if got := (Palette{}).Reband(row); got != want {
			t.Errorf("Reband(%q) = %q, want %q", row, got, want)
		}
	}
}
