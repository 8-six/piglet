package style

import (
	"fmt"
	"hash/fnv"
	"maps"
	"slices"
	"strings"
	"sync"

	"charm.land/glamour/v2"
	gansi "charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
)

const chromaFormatter = "terminal16m"

// config builds glamour's style sheet from the palette and the theme's syntax tokens.
func config(theme *fe.Theme) gansi.StyleConfig {
	palette := Resolve(theme)
	fg := func(token Token) gansi.StylePrimitive {
		return gansi.StylePrimitive{Color: hexOf(palette.Color(token))}
	}

	cfg := gansi.StyleConfig{
		Document: gansi.StyleBlock{StylePrimitive: fg(FgBase)},
		BlockQuote: gansi.StyleBlock{
			StylePrimitive: fg(FgSubtle), Indent: new(uint(1)), IndentToken: new(BorderThin + " "),
		},
		List:          gansi.StyleList{StyleBlock: gansi.StyleBlock{StylePrimitive: fg(FgBase)}, LevelIndent: indent},
		Item:          gansi.StylePrimitive{BlockPrefix: Bullet + " "},
		Enumeration:   gansi.StylePrimitive{BlockPrefix: ". "},
		Heading:       gansi.StyleBlock{StylePrimitive: bold(fg(Primary))},
		H1:            gansi.StyleBlock{StylePrimitive: bold(fg(Primary))},
		Strong:        gansi.StylePrimitive{Bold: new(true)},
		Emph:          gansi.StylePrimitive{Italic: new(true)},
		Strikethrough: gansi.StylePrimitive{CrossedOut: new(true)},
		HorizontalRule: gansi.StylePrimitive{
			Color: hexOf(palette.Color(Separator)), Format: "\n" + strings.Repeat(SectionSeparator, ruleWidth) + "\n",
		},
		Link:     gansi.StylePrimitive{Color: hexOf(palette.Color(Info)), Underline: new(true)},
		LinkText: bold(fg(Info)),
		Code: gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{
			Color: hexOf(palette.Color(Secondary)), BackgroundColor: hexOf(palette.Color(BgLeastVisible)),
			Prefix: codePad, Suffix: codePad,
		}},
		CodeBlock: gansi.StyleCodeBlock{
			StyleBlock: gansi.StyleBlock{
				StylePrimitive: gansi.StylePrimitive{
					Color: hexOf(palette.Color(FgSubtle)), BackgroundColor: hexOf(palette.Color(BgLeastVisible)),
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

	piMarkdown(&cfg, palette, fg)

	return cfg
}

// piMarkdown styles Markdown as Pi does.
func piMarkdown(cfg *gansi.StyleConfig, palette Palette, fg func(Token) gansi.StylePrimitive) {
	bullet := fg(MdListBullet)

	cfg.Heading = gansi.StyleBlock{StylePrimitive: bold(fg(MdHeading))}
	cfg.H1 = gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{
		Color: hexOf(palette.Color(MdHeading)), Bold: new(true), Underline: new(true),
	}}
	cfg.H2 = cfg.Heading
	cfg.H3 = cfg.Heading
	cfg.H4 = gansi.StyleBlock{StylePrimitive: fg(MdHeading)}
	cfg.H5 = cfg.H4
	cfg.H6 = cfg.H4
	// Glamour paints a list's marker in the text's colour; the marker carries its own, as Pi paints it.
	cfg.Item = gansi.StylePrimitive{BlockPrefix: palette.Fg(MdListBullet, "-") + " "}
	cfg.Enumeration = gansi.StylePrimitive{BlockPrefix: ". "}
	cfg.Task = gansi.StyleTask{
		StylePrimitive: bullet,
		Ticked:         palette.Fg(MdListBullet, "[x]") + " ",
		Unticked:       palette.Fg(MdListBullet, "[ ]") + " ",
	}
	rule := func(s string) *string { return new(palette.Fg(MdHr, s)) }
	cfg.Table.ColumnSeparator = rule(FrameVertical)
	cfg.Table.RowSeparator = rule(FrameHorizontal)
	cfg.Table.CenterSeparator = rule("┼")
	cfg.Code = gansi.StyleBlock{StylePrimitive: fg(MdCode)}
	cfg.Link = gansi.StylePrimitive{Color: hexOf(palette.Color(MdLinkURL)), Format: "({{.text}})"}
	cfg.LinkText = gansi.StylePrimitive{Color: hexOf(palette.Color(MdLink)), Underline: new(true)}
	cfg.BlockQuote = gansi.StyleBlock{
		StylePrimitive: gansi.StylePrimitive{Color: hexOf(palette.Color(MdQuote)), Italic: new(true)},
		Indent:         new(uint(1)), IndentToken: new(BorderThin + " "),
	}
	cfg.HorizontalRule = gansi.StylePrimitive{
		Color: hexOf(palette.Color(MdHr)), Format: "\n" + MixRule + "\n",
	}
	cfg.CodeBlock.Color = hexOf(palette.Color(MdCodeBlock))
}

// MixRule is Markdown's horizontal rule, stretched by the chat.
var MixRule = strings.Repeat(SectionSeparator, ruleWidth) //nolint:gochecknoglobals // a constant string

// chromaTheme registers the syntax colours of the theme with chroma and returns the style's name.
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

		if theme.Dark {
			return entry(theme.Colors[token])
		}

		return entry(palette.readable(theme.Colors[token]))
	}

	entries := chroma.StyleEntries{
		chroma.Background: entry(""), chroma.Text: entry(palette.Color(FgBase)),
		chroma.Comment: syntax("syntaxComment"), chroma.CommentPreproc: syntax("syntaxComment"),
		chroma.Keyword: syntax("syntaxKeyword"), chroma.KeywordReserved: syntax("syntaxKeyword"),
		chroma.KeywordNamespace: syntax("syntaxKeyword"), chroma.KeywordType: syntax("syntaxType"),
		chroma.Operator: syntax("syntaxOperator"), chroma.Punctuation: syntax("syntaxPunctuation"),
		chroma.Name: syntax("syntaxVariable"), chroma.NameBuiltin: syntax("syntaxFunction"),
		chroma.NameClass: syntax("syntaxType"), chroma.NameFunction: syntax("syntaxFunction"),
		chroma.LiteralNumber: syntax("syntaxNumber"), chroma.LiteralString: syntax("syntaxString"),
		chroma.GenericDeleted: syntax("toolDiffRemoved"), chroma.GenericInserted: syntax("toolDiffAdded"),
	}

	return registerStyle(entries)
}

// registerStyle registers the entries under a name derived from them, once, and returns the name.
func registerStyle(entries chroma.StyleEntries) string {
	hash := fnv.New64a()

	for _, token := range slices.Sorted(maps.Keys(entries)) {
		_, _ = fmt.Fprintf(hash, "%d=%s;", token, entries[token]) // hash writes never fail
	}

	name := fmt.Sprintf("piglin-%x", hash.Sum64())

	chromaMu.Lock()
	defer chromaMu.Unlock()

	if _, ok := chromastyles.Registry[name]; !ok {
		chromastyles.Register(chroma.MustNewStyle(name, entries))
	}

	return name
}

// chromaMu guards chroma's global style registry.
var chromaMu sync.Mutex //nolint:gochecknoglobals // chroma's registry is global

func bold(p gansi.StylePrimitive) gansi.StylePrimitive {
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

// Markdown renders Markdown in the theme's colours.
type Markdown struct {
	mu        sync.Mutex // guards colors and renderers; chroma's style registry is shared, so renders are serialised
	colors    map[string]string
	renderers map[int]*glamour.TermRenderer
	plain     map[int]*glamour.TermRenderer // RenderPlain's, which use no colours and survive theme changes
	lexers    map[string]chroma.Lexer       // by the language of a fence, nil for one chroma does not know
}

// Render returns src as styled lines wrapped at width, with surrounding blank lines trimmed.
func (m *Markdown) Render(theme *fe.Theme, width int, src string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	var colors map[string]string
	if theme != nil {
		colors = theme.Colors
	}

	if m.renderers == nil || !maps.Equal(m.colors, colors) {
		m.colors = maps.Clone(colors)
		m.renderers = map[int]*glamour.TermRenderer{}
	}

	// Laid out without a width, a table is as wide as its content and each item is one row to wrap under its text.
	free, err := m.renderAt(theme, 0, src)
	if err != nil {
		return "", err
	}

	rows := strings.Split(free, "\n")

	if hasWideTable(rows, width) {
		fitted, err := m.renderAt(theme, width, src)
		if err != nil {
			return "", err
		}

		rows = fitTables(rows, strings.Split(fitted, "\n"), width)
	}

	return strings.Join(wrapRows(rows, width), "\n"), nil
}

// Code returns source in the syntax colours of lang, one line per line of source. An unknown language stays plain.
func (m *Markdown) Code(theme *fe.Theme, lang, source string) string {
	m.mu.Lock()
	defer m.mu.Unlock()

	lexer := m.lexer(lang)
	if lexer == nil {
		lexer = lexers.Analyse(source)
	}

	if lexer == nil {
		lexer = lexers.Fallback
	}

	tokens, err := chroma.Coalesce(lexer).Tokenise(nil, source)
	if err != nil {
		return source
	}

	var out strings.Builder

	colours := chromastyles.Get(chromaTheme(theme, Resolve(theme)))

	err = formatters.Get(chromaFormatter).Format(&out, colours, tokens)
	if err != nil {
		return source
	}

	return strings.TrimSuffix(out.String(), "\n")
}

// RenderPlain lays out Markdown without color.
func (m *Markdown) RenderPlain(width int, src string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.plain == nil {
		m.plain = map[int]*glamour.TermRenderer{}
	}

	renderer, ok := m.plain[width]
	if !ok {
		var err error

		renderer, err = glamour.NewTermRenderer(glamour.WithStyles(plainConfig()), glamour.WithWordWrap(width))
		if err != nil {
			return "", fmt.Errorf("plain markdown renderer at width %d: %w", width, err)
		}

		m.plain[width] = renderer
	}

	return render(renderer, src)
}

// lexer is chroma's lexer for lang, nil for none. Chroma goes through the file patterns of all its lexers for a name it
// does not know, so the answer is kept.
//
//nolint:ireturn // chroma's own type
func (m *Markdown) lexer(lang string) chroma.Lexer {
	found, ok := m.lexers[lang]
	if ok {
		return found
	}

	if m.lexers == nil {
		m.lexers = map[string]chroma.Lexer{}
	}

	m.lexers[lang] = lexers.Get(lang)

	return m.lexers[lang]
}

// renderAt is src as glamour lays it out at width, 0 for no width.
func (m *Markdown) renderAt(theme *fe.Theme, width int, src string) (string, error) {
	renderer, ok := m.renderers[width]
	if !ok {
		var err error

		renderer, err = glamour.NewTermRenderer(
			glamour.WithStyles(config(theme)),
			glamour.WithWordWrap(width),
			glamour.WithChromaFormatter(chromaFormatter),
		)
		if err != nil {
			return "", fmt.Errorf("markdown renderer at width %d: %w", width, err)
		}

		m.renderers[width] = renderer
	}

	return render(renderer, src)
}

// plainConfig is glamour's plain style without emphasis marks or margin.
func plainConfig() gansi.StyleConfig {
	c := styles.ASCIIStyleConfig
	zero := uint(0)

	c.Document.Margin = &zero
	c.Strong.BlockPrefix, c.Strong.BlockSuffix = "", ""
	c.Emph.BlockPrefix, c.Emph.BlockSuffix = "", ""

	return c
}

func render(renderer *glamour.TermRenderer, src string) (string, error) {
	out, err := renderer.Render(src)
	if err != nil {
		return "", fmt.Errorf("render markdown: %w", err)
	}

	return trimBlank(out), nil
}
