package style

import (
	"fmt"
	"hash/fnv"
	"maps"
	"slices"
	"strings"
	"sync"

	"charm.land/glamour/v2/ansi"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/styles"
)

// ruleWidth is the cells of a horizontal rule; indent the cells of list nesting and code block margin.
const (
	ruleWidth = 8
	indent    = 2
	codePad   = " " // the cell inline code keeps inside its background on each side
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
		Code: ansi.StyleBlock{StylePrimitive: ansi.StylePrimitive{
			Color:           hexOf(palette.Color(Secondary)),
			BackgroundColor: hexOf(palette.Color(BgLeastVisible)),
			Prefix:          codePad,
			Suffix:          codePad,
		}},
		CodeBlock: ansi.StyleCodeBlock{
			StyleBlock: ansi.StyleBlock{
				StylePrimitive: ansi.StylePrimitive{
					Color:           hexOf(palette.Color(FgSubtle)),
					BackgroundColor: hexOf(palette.Color(BgLeastVisible)),
				},
				Margin: new(uint(indent)),
			},
			Theme: chromaTheme(theme, palette),
		},
	}

	cfg.H2 = cfg.Heading
	cfg.H3 = cfg.Heading
	cfg.H4 = cfg.Heading
	cfg.H5 = cfg.Heading
	cfg.H6 = cfg.Heading

	return cfg
}

// chromaTheme registers the syntax colours of the theme with chroma and returns the style's name. glamour registers its
// own Chroma style once per process under one name, so a theme switch would keep the first theme's colours; a style
// named after its colours changes with the theme. A token the theme leaves out keeps the terminal's colour.
func chromaTheme(theme *fe.Theme, palette Palette) string {
	background := palette.Color(BgLeastVisible)

	entry := func(colour string) string {
		var parts []string

		if colour != "" {
			parts = append(parts, colour)
		}

		if background != "" {
			parts = append(parts, "bg:"+background)
		}

		return strings.Join(parts, " ")
	}

	syntax := func(token string) string {
		if theme == nil {
			return entry("")
		}

		return entry(theme.Colors[token])
	}

	entries := chroma.StyleEntries{
		chroma.Background:       entry(""),
		chroma.Text:             entry(palette.Color(FgBase)),
		chroma.Comment:          syntax("syntaxComment"),
		chroma.CommentPreproc:   syntax("syntaxComment"),
		chroma.Keyword:          syntax("syntaxKeyword"),
		chroma.KeywordReserved:  syntax("syntaxKeyword"),
		chroma.KeywordNamespace: syntax("syntaxKeyword"),
		chroma.KeywordType:      syntax("syntaxType"),
		chroma.Operator:         syntax("syntaxOperator"),
		chroma.Punctuation:      syntax("syntaxPunctuation"),
		chroma.Name:             syntax("syntaxVariable"),
		chroma.NameBuiltin:      syntax("syntaxFunction"),
		chroma.NameClass:        syntax("syntaxType"),
		chroma.NameFunction:     syntax("syntaxFunction"),
		chroma.LiteralNumber:    syntax("syntaxNumber"),
		chroma.LiteralString:    syntax("syntaxString"),
		chroma.GenericDeleted:   syntax("toolDiffRemoved"),
		chroma.GenericInserted:  syntax("toolDiffAdded"),
	}

	return registerStyle(entries)
}

// registerStyle registers the entries under a name derived from them, once, and returns the name.
func registerStyle(entries chroma.StyleEntries) string {
	hash := fnv.New64a()

	for _, token := range slices.Sorted(maps.Keys(entries)) {
		_, _ = fmt.Fprintf(hash, "%d=%s;", token, entries[token]) // hash writes never fail
	}

	name := fmt.Sprintf("pig-crush-%x", hash.Sum64())

	chromaMu.Lock()
	defer chromaMu.Unlock()

	if _, ok := styles.Registry[name]; !ok {
		styles.Register(chroma.MustNewStyle(name, entries))
	}

	return name
}

// chromaMu guards chroma's global style registry.
var chromaMu sync.Mutex //nolint:gochecknoglobals // chroma's registry is global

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
