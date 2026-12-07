// Package style maps Crush's colour tokens onto the active PiG theme and renders Markdown in them.
package style

import (
	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

// Token is a Crush colour name.
type Token string

// Crush colour tokens.
const (
	Primary        Token = "primary"
	Secondary      Token = "secondary"
	FgBase         Token = "fgBase"
	FgSubtle       Token = "fgSubtle"
	FgMoreSubtle   Token = "fgMoreSubtle"
	FgMostSubtle   Token = "fgMostSubtle"
	OnPrimary      Token = "onPrimary"
	BgBase         Token = "bgBase"
	BgMostVisible  Token = "bgMostVisible"
	BgLessVisible  Token = "bgLessVisible"
	BgLeastVisible Token = "bgLeastVisible"
	Separator      Token = "separator"

	Success           Token = "success"
	SuccessMoreSubtle Token = "successMoreSubtle"
	SuccessMostSubtle Token = "successMostSubtle"
	Error             Token = "error"
	Destructive       Token = "destructive"
	DestructiveSubtle Token = "destructiveSubtle"
	Warning           Token = "warning"
	WarningSubtle     Token = "warningSubtle"
	Info              Token = "info"
	InfoMoreSubtle    Token = "infoMoreSubtle"
	InfoMostSubtle    Token = "infoMostSubtle"

	// DiffAdded, DiffRemoved and DiffContext colour the lines of a diff as PiG's tool cards do: added, removed, and the
	// unchanged context around them.
	DiffAdded   Token = "diffAdded"
	DiffRemoved Token = "diffRemoved"
	DiffContext Token = "diffContext"
)

// roles is the one place Crush tokens meet PiG theme tokens. onPrimary has no PiG counterpart: the page background is
// the colour that reads on the accent in both the dark and the light theme.
//
//nolint:gochecknoglobals // the one token table
var roles = map[Token]string{
	Primary:        "accent",
	Secondary:      "border",
	FgBase:         "text",
	FgSubtle:       "muted",
	FgMoreSubtle:   "dim",
	FgMostSubtle:   "thinkingOff",
	OnPrimary:      "pageBg",
	BgBase:         "pageBg",
	BgMostVisible:  "selectedBg",
	BgLessVisible:  "toolPendingBg",
	BgLeastVisible: "cardBg",
	Separator:      "borderMuted",

	Success:           "success",
	SuccessMoreSubtle: "toolDiffAdded",
	SuccessMostSubtle: "toolSuccessBg",
	Error:             "error",
	Destructive:       "error",
	DestructiveSubtle: "toolErrorBg",
	Warning:           "warning",
	WarningSubtle:     "searchMatchBg",
	Info:              "mdLink",
	InfoMoreSubtle:    "thinkingLow",
	InfoMostSubtle:    "infoBg",

	DiffAdded:   "toolDiffAdded",
	DiffRemoved: "toolDiffRemoved",
	DiffContext: "toolDiffContext",
}

// Tokens lists every Crush token.
func Tokens() []Token {
	tokens := make([]Token, 0, len(roles))
	for token := range roles {
		tokens = append(tokens, token)
	}

	return tokens
}

// Palette holds each Crush token as "#rrggbb". A token the theme leaves at the terminal's colour is absent.
type Palette map[Token]string

// Resolve builds the palette of a theme; a nil theme gives an empty palette.
func Resolve(theme *fe.Theme) Palette {
	palette := Palette{}
	if theme == nil {
		return palette
	}

	for token, role := range roles {
		if hex, ok := theme.Colors[role]; ok {
			palette[token] = hex
		}
	}

	return palette
}

// Color returns the token's "#rrggbb", or "" for the terminal's own colour.
func (p Palette) Color(token Token) string {
	return p[token]
}
