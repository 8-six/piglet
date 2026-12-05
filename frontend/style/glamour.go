package style

import (
	"strings"

	"charm.land/glamour/v2/ansi"
	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"
)

// ruleWidth is the cells of a horizontal rule; indent the cells of list nesting and code block margin.
const (
	ruleWidth = 8
	indent    = 2
)

// config builds glamour's style sheet from the palette and the theme's syntax tokens.
func config(theme *fe.Theme) ansi.StyleConfig {
	palette := Resolve(theme)
	fg := func(token Token) ansi.StylePrimitive { return ansi.StylePrimitive{Color: hexOf(palette.Color(token))} }

	cfg := ansi.StyleConfig{
		Document: ansi.StyleBlock{StylePrimitive: fg(FgBase)},
		BlockQuote: ansi.StyleBlock{
			StylePrimitive: fg(FgSubtle),
			Indent:         new(uint(1)),
			IndentToken:    new(BorderThin + " "),
		},
		List:          ansi.StyleList{StyleBlock: ansi.StyleBlock{StylePrimitive: fg(FgBase)}, LevelIndent: indent},
		Heading:       ansi.StyleBlock{StylePrimitive: bold(fg(Primary))},
		H1:            ansi.StyleBlock{StylePrimitive: bold(fg(Primary))},
		Strong:        ansi.StylePrimitive{Bold: new(true)},
		Emph:          ansi.StylePrimitive{Italic: new(true)},
		Strikethrough: ansi.StylePrimitive{CrossedOut: new(true)},
		HorizontalRule: ansi.StylePrimitive{
			Color:  hexOf(palette.Color(Separator)),
			Format: "\n" + strings.Repeat(SectionSeparator, ruleWidth) + "\n",
		},
		Link:     ansi.StylePrimitive{Color: hexOf(palette.Color(Info)), Underline: new(true)},
		LinkText: bold(fg(Info)),
		Code:     ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{Color: hexOf(palette.Color(Secondary))}},
		CodeBlock: ansi.StyleCodeBlock{
			StyleBlock: ansi.StyleBlock{StylePrimitive: fg(FgSubtle), Margin: new(uint(indent))},
			Chroma:     chroma(theme, palette),
		},
	}

	cfg.H2 = cfg.Heading
	cfg.H3 = cfg.Heading
	cfg.H4 = cfg.Heading
	cfg.H5 = cfg.Heading
	cfg.H6 = cfg.Heading

	return cfg
}

// chroma colours code by the theme's syntax tokens; a token the theme leaves out keeps the terminal's colour.
func chroma(theme *fe.Theme, palette Palette) *ansi.Chroma {
	syntax := func(token string) ansi.StylePrimitive {
		if theme == nil {
			return ansi.StylePrimitive{}
		}

		return ansi.StylePrimitive{Color: hexOf(theme.Colors[token])}
	}

	return &ansi.Chroma{
		Text:             ansi.StylePrimitive{Color: hexOf(palette.Color(FgBase))},
		Comment:          syntax("syntaxComment"),
		CommentPreproc:   syntax("syntaxComment"),
		Keyword:          syntax("syntaxKeyword"),
		KeywordReserved:  syntax("syntaxKeyword"),
		KeywordNamespace: syntax("syntaxKeyword"),
		KeywordType:      syntax("syntaxType"),
		Operator:         syntax("syntaxOperator"),
		Punctuation:      syntax("syntaxPunctuation"),
		Name:             syntax("syntaxVariable"),
		NameBuiltin:      syntax("syntaxFunction"),
		NameClass:        syntax("syntaxType"),
		NameFunction:     syntax("syntaxFunction"),
		LiteralNumber:    syntax("syntaxNumber"),
		LiteralString:    syntax("syntaxString"),
		GenericDeleted:   syntax("toolDiffRemoved"),
		GenericInserted:  syntax("toolDiffAdded"),
	}
}

func bold(p ansi.StylePrimitive) ansi.StylePrimitive {
	p.Bold = new(true)

	return p
}

func trimBlank(s string) string {
	return strings.Trim(s, "\n")
}

func hexOf(hex string) *string {
	if hex == "" {
		return nil
	}

	return &hex
}
