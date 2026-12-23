package style

import (
	"fmt"
	"image/color"

	"charm.land/lipgloss/v2"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// Styles holds the theme's named tokens.
type Styles struct {
	Palette

	Text        Token
	TextMuted   Token
	TextSubtle  Token
	Accent      Token
	Info        Token
	Success     Token
	Warning     Token
	Error       Token
	Border      Token
	BorderFocus Token
	Surface     Token
	SelBg       Token
	SelFg       Token
	Chip        Token
	Dark        bool
}

// NewStyles resolves theme. A nil theme uses the terminal palette; missing tokens get defaults.
func NewStyles(theme *fe.Theme) Styles {
	s := Styles{
		Text: Text, TextMuted: TextMuted, TextSubtle: TextSubtle, Accent: Accent,
		Info: Info, Success: Success, Warning: Warning, Error: Error,
		Border: Border, BorderFocus: BorderFocus, Surface: Surface,
		SelBg: SelBg, SelFg: SelFg, Chip: Chip,
		Dark: true,
	}
	if theme == nil {
		return s
	}

	s.Dark = theme.Dark
	s.Palette = Palette{}

	for token, role := range roles {
		if hex, ok := theme.Colors[role]; ok {
			s.Palette[token] = hex
		}
	}

	lightDark := lipgloss.LightDark(s.Dark)
	for token, pair := range tokenDefaults {
		if _, ok := s.Palette[token]; ok {
			continue
		}

		// LightDark takes the colour for a light background first, then the one for a dark background.
		s.Palette[token] = hexColor(lightDark(lipgloss.Color(pair[1]), lipgloss.Color(pair[0])))
	}

	if !s.Dark {
		s.darkenText()
	}

	return s
}

const (
	accentDark   = "#a798d7"
	accentLight  = "#6c4ea6"
	successDark  = "#7bc48a"
	successLight = "#297441"
	errorDark    = "#e57373"
	errorLight   = "#b3261e"
)

// piMuted is the muted grey of Pi's dark theme, and its light theme's darkened to read on a card.
var piMuted = [2]string{"#9da5a9", "#60686d"} //nolint:gochecknoglobals // a fallback pair

// tokenDefaults maps each token to its fallback colour for a dark appearance and for a light appearance.
var tokenDefaults = map[Token][2]string{ //nolint:gochecknoglobals // the one fallback table
	Text:              {"#e2e0e8", "#2c2a27"},
	TextMuted:         {"#b9b7c4", "#59554f"},
	TextSubtle:        {"#9693a3", "#6b6660"},
	FgMostSubtle:      {"#8f8c9e", "#6b655e"},
	Accent:            {accentDark, accentLight},
	Info:              {"#8ab4f8", "#1f5fbf"},
	Success:           {successDark, successLight},
	Warning:           {"#e0b34f", "#8a5a00"},
	Error:             {errorDark, errorLight},
	Border:            {"#8b87a1", "#8f8a7e"},
	BorderFocus:       {accentDark, accentLight},
	Surface:           {"#30303d", "#f0eee8"},
	SelBg:             {"#3b3750", "#d9d2ee"},
	SelFg:             {"#ffffff", "#1d1b18"},
	Chip:              {accentDark, accentLight},
	BashMode:          {"#a6da95", "#588458"},
	OnPrimary:         {"#1c1b22", "#faf9f5"},
	BgBase:            {"#24232c", "#faf9f5"},
	BgLessVisible:     {"#2c2b37", "#ebe8e0"},
	Separator:         {"#56546a", "#b7b1a6"},
	SuccessMoreSubtle: {successDark, successLight},
	SuccessMostSubtle: {"#213c34", "#deeee4"},
	DestructiveSubtle: {"#3d2727", "#f1e2dc"},
	WarningSubtle:     {"#3d3a1e", "#ecebdc"},
	InfoMoreSubtle:    {"#9aa8d8", "#4e5f91"},
	InfoMostSubtle:    {"#2b3044", "#e4e8f4"},
	DiffAdded:         {successDark, successLight},
	DiffRemoved:       {errorDark, errorLight},
	DiffContext:       {"#b9b7c4", "#59554f"},
	// Pi's own roles, the values of its dark and light themes.
	ToolPendingBg:     {"#34383a", "#e4e5e6"},
	ToolSuccessBg:     {"#254131", "#dee9e1"},
	ToolErrorBg:       {"#5b282a", "#eee2e1"},
	ToolTitle:         {"#dee0e1", "#3b3f41"},
	ToolOutput:        piMuted,
	MdHeading:         {"#cd9a22", "#896200"},
	MdLink:            {"#69add0", "#2c6f8f"},
	MdLinkURL:         piMuted,
	MdCode:            {"#a798d7", "#7157b0"},
	MdCodeBlock:       {"#68b78d", "#2f7552"},
	MdCodeBlockBorder: piMuted,
	MdQuote:           piMuted,
	MdQuoteBorder:     piMuted,
	MdHr:              piMuted,
	MdListBullet:      {"#a798d7", "#7157b0"},
}

func hexColor(c color.Color) string {
	r, g, b, _ := c.RGBA()

	const rgbShift = 8

	//nolint:gosec // RGBA returns 16-bit channels
	return fmt.Sprintf("#%02x%02x%02x", uint8(r>>rgbShift), uint8(g>>rgbShift), uint8(b>>rgbShift))
}

// Reverse paints s in reverse video, the cursor and no-colour fallback.
func Reverse(s string) string { return "\x1b[7m" + s + "\x1b[27m" }

// Underline paints s underlined; the only place the underline escape is written.
func Underline(s string) string { return "\x1b[4m" + s + "\x1b[24m" }

// Reset ends any active text style; the only place the reset escape is written outside [Palette].
const Reset = "\x1b[0m"

// TokenStyle is token as a lipgloss style.
//
//nolint:revive // bold selects the emphasis style
func TokenStyle(palette Palette, token Token, bold bool) lipgloss.Style {
	styleObj := lipgloss.NewStyle()
	if bold {
		styleObj = styleObj.Bold(true)
	}

	if hex := palette.Color(token); hex != "" {
		styleObj = styleObj.Foreground(lipgloss.Color(hex))
	}

	return styleObj
}
