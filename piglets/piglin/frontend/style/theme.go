package style

import (
	"slices"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/colorprofile"
)

// The themes a user can pick.
const (
	ThemeAuto         = "auto" // derived, or the PiG theme the user picked, or what a terminal with fewer colours allows
	ThemeDerived      = "derived"
	ThemeHighContrast = "high-contrast"
	ThemeANSI         = "ansi"
	ThemeMono         = "mono"
	ThemePiG          = "pig" // the colours of PiG's theme
)

// Themes are the names of the themes, the default first.
func Themes() []string {
	return []string{ThemeAuto, ThemeDerived, ThemeHighContrast, ThemeANSI, ThemeMono, ThemePiG}
}

// Request is what the colours are computed from.
type Request struct {
	Theme      string    // one of [Themes]
	Accent     string    // "#rrggbb", or "" for the design kit's
	Background string    // "#rrggbb" as the terminal reported it, "" while unknown
	PiG        *fe.Theme // PiG's theme, which extensions paint with
	Profile    colorprofile.Profile
}

// Set is the colours of the whole screen.
type Set struct {
	Page    Palette
	Raised  Palette // the colours on an overlay, which reads against its own background
	Profile colorprofile.Profile
	Dark    bool
}

// Resolve computes the colours of a request. It takes about a millisecond, so callers keep the answer.
func Resolve(r Request) Set {
	name := r.theme()

	switch name {
	case ThemeMono:
		return Set{Page: monoPalette(), Raised: monoPalette(), Profile: min(r.Profile, colorprofile.ASCII), Dark: true}
	case ThemeANSI:
		p := ansiPalette()

		return Set{Page: p, Raised: p, Profile: min(r.Profile, colorprofile.ANSI), Dark: r.dark()}
	}

	page := r.background()
	accent, ok := parseHex(r.Accent)

	if !ok {
		accent = oklch{L: 0.68, C: 0.15, H: 285}.rgb() //nolint:mnd // the design kit's violet
	}

	var own map[string]string // the theme's colours, which win over the computed ones

	if name == ThemePiG && r.PiG != nil {
		own = r.PiG.Colors
		if rgb, named := parseHex(own["accent"]); named && !ok {
			accent = rgb
		}
	}

	want := normalTargets
	if name == ThemeHighContrast {
		want = strictTargets
	}

	base := newLayer(page, page, accent, want)
	set := Set{Page: base.palette(), Profile: r.Profile, Dark: base.dark}

	overlay, _ := parseHex(set.Page[Overlay])
	over := newLayer(overlay, page, accent, want)
	set.Raised = over.palette()
	set.Raised[Overlay] = set.Page[Overlay]

	base.adopt(set.Page, own)
	over.adopt(set.Raised, own)

	return set
}

// theme is the theme that applies: a terminal with fewer colours wins over the user's choice.
func (r Request) theme() string {
	switch {
	case r.Profile < colorprofile.ANSI, r.Theme == ThemeMono:
		return ThemeMono
	case r.Profile == colorprofile.ANSI, r.Theme == ThemeANSI:
		return ThemeANSI
	case r.Theme == ThemeDerived, r.Theme == ThemeHighContrast, r.Theme == ThemePiG:
		return r.Theme
	case r.PiG != nil && !slices.Contains([]string{"", "dark", "light", "system"}, r.PiG.Name):
		return ThemePiG
	default:
		return ThemeDerived
	}
}

func (r Request) dark() bool { return r.PiG == nil || r.PiG.Dark }

// background is the terminal's, or a usual one of the appearance PiG found while the terminal has not answered.
func (r Request) background() [3]int {
	const darkGuess, lightGuess = 0x18, 0xff

	if rgb, ok := parseHex(r.Background); ok {
		return rgb
	}

	if r.dark() {
		return [3]int{darkGuess, darkGuess, darkGuess}
	}

	return [3]int{lightGuess, lightGuess, lightGuess}
}

// faint is the value of a token that paints as faint text, for a theme without the colour.
const faint = "faint"

// monoPalette has no colours: bold, underline, reverse and glyphs tell the states.
func monoPalette() Palette {
	return Palette{TextMuted: faint, TextSubtle: faint, TextDisabled: faint}
}

// Colours that [Screen] writes as the terminal's own. The two greys are not the ones of xterm: colorprofile takes those
// for a lighter colour.
const (
	ansiRed         = "#800000"
	ansiGreen       = "#008000"
	ansiYellow      = "#808000"
	ansiBlue        = "#000080"
	ansiCyan        = "#008080"
	ansiMagenta     = "#800080"
	ansiWhite       = "#949494"
	ansiBrightBlack = "#666666"
)

// ansiPalette has the terminal's own colours and paints no surface, so [Palette.Fill] reverses.
func ansiPalette() Palette {
	p := Palette{
		TextMuted: faint, TextSubtle: ansiBrightBlack, TextDisabled: faint,
		Border: ansiBrightBlack, BorderStrong: ansiBrightBlack,
		Accent: ansiBlue, AccentText: ansiBlue,
		Success: ansiGreen, Warning: ansiYellow, Danger: ansiRed, Info: ansiCyan,
		SyntaxKeyword: ansiBlue, SyntaxFunction: ansiCyan, SyntaxType: ansiCyan,
		SyntaxString: ansiGreen, SyntaxNumber: ansiYellow,
	}

	hues := []string{ansiBlue, ansiCyan, ansiGreen, ansiYellow, ansiRed, ansiMagenta, ansiBrightBlack, ansiWhite}
	for i, token := range Series() {
		p[token] = hues[i]
	}

	return p
}

// roles are the colours of a PiG theme that stand for a token, the first that a theme names for a token wins.
//
//nolint:gochecknoglobals // the one table where PiG's tokens meet the kit's
var roles = []struct {
	pig   string
	token Token
}{
	{"text", Text},
	{"muted", TextMuted},
	{"dim", TextSubtle},
	{"accent", AccentText},
	{"success", Success},
	{"warning", Warning},
	{"error", Danger},
	{"borderMuted", Border},
	{"border", Border},
	{"borderAccent", BorderStrong},
	{"mdLink", AccentText},
	{"mdLinkUrl", TextMuted},
	{"mdHeading", Text},
	{"mdCode", Text},
	{"mdCodeBlock", Text},
	{"mdCodeBlockBorder", TextSubtle},
	{"mdQuote", TextMuted},
	{"mdQuoteBorder", Border},
	{"mdHr", Border},
	{"mdListBullet", TextSubtle},
	{"toolTitle", Text},
	{"toolOutput", TextMuted},
	{"toolDiffAdded", Success},
	{"toolDiffRemoved", Danger},
	{"toolDiffContext", TextMuted},
	{"userMessageText", Text},
	{"customMessageText", TextMuted},
	{"customMessageLabel", AccentText},
	{"searchMatchText", Text},
	{"thinkingText", TextMuted},
	{"thinkingOff", TextSubtle},
	{"thinkingMinimal", TextSubtle},
	{"thinkingLow", TextMuted},
	{"thinkingMedium", TextMuted},
	{"thinkingHigh", Text},
	{"thinkingXhigh", Text},
	{"thinkingMax", Text},
	{"scrollbarThumb", TextMuted},
	{"scrollbarTrack", Border},
	{"syntaxComment", TextMuted},
	{"syntaxKeyword", SyntaxKeyword},
	{"syntaxFunction", SyntaxFunction},
	{"syntaxVariable", Text},
	{"syntaxString", SyntaxString},
	{"syntaxNumber", SyntaxNumber},
	{"syntaxType", SyntaxType},
	{"syntaxOperator", TextMuted},
	{"syntaxPunctuation", TextMuted},
	{"bashMode", Success},
}

// bands are the backgrounds of a PiG theme.
//
//nolint:gochecknoglobals // as above
var bands = []struct {
	pig   string
	token Token
}{
	{"selectedBg", Selected},
	{"userMessageBg", Surface},
	{"customMessageBg", Surface},
	{"toolPendingBg", Surface},
	{"toolSuccessBg", SuccessBg},
	{"toolErrorBg", DangerBg},
	{"searchMatchBg", WarningBg},
	{"cardBg", Surface},
	{"infoBg", InfoBg},
	{"pageBg", Base},
}

// adopt puts the text colours of a PiG theme into p, moved where they would not read. The surfaces stay computed.
func (l layer) adopt(p Palette, own map[string]string) {
	if own == nil {
		return
	}

	surface, _ := parseHex(p[Surface])
	seen := map[Token]bool{}

	least := map[Token]float64{
		Text: l.want.status, TextSubtle: l.want.subtle, Border: 1, BorderStrong: l.want.borderStrong,
	}

	for _, role := range roles {
		rgb, ok := parseHex(own[role.pig])
		if !ok || seen[role.token] {
			continue
		}

		target, named := least[role.token]
		if !named {
			target = l.want.accentText
		}

		seen[role.token] = true
		p[role.token] = hexOfRGB(l.keep(rgb, target, surface))
	}
}
