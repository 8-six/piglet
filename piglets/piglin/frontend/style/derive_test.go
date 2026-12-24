package style

import (
	"testing"

	"github.com/charmbracelet/colorprofile"
)

// ratio is the contrast of two tokens.
func ratio(t *testing.T, p Palette, a, b Token) float64 {
	t.Helper()

	first, okA := p.rgb(a)
	second, okB := p.rgb(b)

	if !okA || !okB {
		t.Fatalf("%s or %s has no colour", a, b)
	}

	return contrast(first, second)
}

//nolint:gocognit // every theme, background, accent and layer
func TestLayer_ReachesTheTargetsOnAnyBackground(t *testing.T) {
	t.Parallel()

	for _, theme := range []struct {
		name string
		want targets
	}{{ThemeDerived, normalTargets}, {ThemeHighContrast, strictTargets}} {
		for _, back := range []string{"#000000", "#181818", "#1e1e2e", "#002b36", "#fdf6e3", "#ffffff"} {
			for _, accent := range []string{"", "#00a86b", "#ffff00", "#102040"} {
				set := Resolve(Request{
					Theme: theme.name, Background: back, Accent: accent, Profile: colorprofile.TrueColor,
				})

				for layer, p := range map[string]Palette{"page": set.Page, "raised": set.Raised} {
					for _, tt := range []struct {
						token, on Token
						least     float64
					}{
						{Text, Base, theme.want.muted}, // an overlay on a middle grey has no room for more
						{TextMuted, Base, theme.want.muted},
						{TextSubtle, Base, theme.want.subtle},
						{AccentText, Surface, theme.want.accentText},
						{Accent, Base, theme.want.accent},
						{OnAccent, Accent, 4.5},
						{Danger, DangerBg, theme.want.status},
						{Success, SuccessBg, theme.want.status},
						{Info, InfoBg, theme.want.status},
						{Selected, Base, theme.want.selected},
						{BorderStrong, Base, theme.want.borderStrong},
						{Text, Selected, 4.5},
					} {
						if got := ratio(t, p, tt.token, tt.on); got < tt.least {
							t.Errorf("%s, %s %s, accent %q: %s on %s has %.2f:1, want %.2f",
								theme.name, layer, back, accent, tt.token, tt.on, got, tt.least)
						}
					}
				}
			}
		}
	}
}

func TestLayer_KeepsAnAccentThatStandsOut(t *testing.T) {
	t.Parallel()

	const accent = "#00a86b"

	set := Resolve(Request{Background: "#101010", Accent: accent, Profile: colorprofile.TrueColor})
	if set.Page[Accent] != accent {
		t.Errorf("the accent became %s", set.Page[Accent])
	}
}
