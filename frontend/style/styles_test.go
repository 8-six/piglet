package style

import (
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

func luminance(hex string) float64 {
	var r, g, b float64
	for i, p := range []*float64{&r, &g, &b} {
		var v int
		for _, c := range hex[1+i*2 : 3+i*2] {
			v *= 16
			if c >= 'a' {
				v += int(c-'a') + 10
			} else {
				v += int(c - '0')
			}
		}

		*p = float64(v) / 255
	}

	lin := func(c float64) float64 {
		if c <= 0.03928 {
			return c / 12.92
		}

		return math.Pow((c+0.055)/1.055, 2.4)
	}

	return 0.2126*lin(r) + 0.7152*lin(g) + 0.0722*lin(b)
}

func contrast(a, b string) float64 {
	x, y := luminance(a), luminance(b)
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
