package style

import (
	"strings"
	"testing"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/colorprofile"
)

func TestRequest_PicksTheTheme(t *testing.T) {
	t.Parallel()

	own := &fe.Theme{Name: "dracula", Dark: true}

	for want, requests := range map[string][]Request{
		ThemeDerived: {
			{Profile: colorprofile.TrueColor},
			{Profile: colorprofile.TrueColor, PiG: &fe.Theme{Name: "dark"}},
			{Profile: colorprofile.TrueColor, PiG: own, Theme: ThemeDerived},
			{Profile: colorprofile.ANSI256, Theme: "no such theme"},
		},
		ThemePiG: {{Profile: colorprofile.TrueColor, PiG: own}, {Profile: colorprofile.TrueColor, Theme: ThemePiG}},
		ThemeANSI: {
			{Profile: colorprofile.ANSI, Theme: ThemeDerived}, {Profile: colorprofile.TrueColor, Theme: ThemeANSI},
		},
		ThemeMono:         {{Profile: colorprofile.ASCII, Theme: ThemeANSI}, {Profile: colorprofile.ANSI, Theme: ThemeMono}},
		ThemeHighContrast: {{Profile: colorprofile.TrueColor, Theme: ThemeHighContrast}},
	} {
		for _, r := range requests {
			if got := r.theme(); got != want {
				t.Errorf("%+v picks %q, want %q", r, got, want)
			}
		}
	}
}

func TestResolve_LimitsTheColoursOfTheScreen(t *testing.T) {
	t.Parallel()

	for theme, want := range map[string]colorprofile.Profile{
		ThemeDerived: colorprofile.TrueColor, ThemeANSI: colorprofile.ANSI, ThemeMono: colorprofile.ASCII,
	} {
		if got := Resolve(Request{Theme: theme, Profile: colorprofile.TrueColor}).Profile; got != want {
			t.Errorf("%s writes in %v, want %v", theme, got, want)
		}
	}
}

func TestResolve_GuessesTheBackgroundUntilTheTerminalAnswers(t *testing.T) {
	t.Parallel()

	for back, r := range map[string]Request{
		"#181818": {PiG: &fe.Theme{Dark: true}},
		"#ffffff": {PiG: &fe.Theme{}},
		"#123456": {PiG: &fe.Theme{}, Background: "#123456"},
	} {
		r.Profile = colorprofile.TrueColor

		set := Resolve(r)
		if set.Page[Base] != back || set.Dark != (back != "#ffffff") {
			t.Errorf("%+v: background %s, dark %t", r, set.Page[Base], set.Dark)
		}
	}
}

func TestResolve_APiGThemeKeepsWhatReads(t *testing.T) {
	t.Parallel()

	set := Resolve(Request{
		Theme: ThemePiG, Background: "#ffffff", Profile: colorprofile.TrueColor,
		PiG: &fe.Theme{Colors: map[string]string{"error": "#a00000", "muted": "#d0d0d0"}},
	})

	if set.Page[Danger] != "#a00000" {
		t.Errorf("a red that reads became %s", set.Page[Danger])
	}

	if got := ratio(t, set.Page, TextMuted, Surface); got < normalTargets.accentText {
		t.Errorf("muted text has %.2f:1", got)
	}
}

func BenchmarkResolve(b *testing.B) {
	r := Request{Background: "#1e1e2e", Accent: "#00a86b", Profile: colorprofile.TrueColor}

	for b.Loop() {
		Resolve(r)
	}
}

func TestAnsiPalette_ReachesTheTerminalAsItsOwnColours(t *testing.T) {
	for color, want := range map[string]string{
		ansiRed: "31", ansiGreen: "32", ansiYellow: "33", ansiBlue: "34", ansiMagenta: "35", ansiCyan: "36",
		ansiWhite: "37", ansiBrightBlack: "90",
	} {
		var out strings.Builder

		screen := NewScreen(&out, func(string) string { return "" })
		screen.Limit(colorprofile.ANSI)

		_, err := screen.Write([]byte(Palette{Text: color}.Fg(Text, "x")))
		if err != nil {
			t.Fatal(err)
		}

		if !strings.HasPrefix(out.String(), "\x1b["+want+"m") {
			t.Errorf("%s is written as %q, want %s", color, out.String(), want)
		}
	}
}
