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
	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/alecthomas/chroma/v2"
	"github.com/alecthomas/chroma/v2/formatters"
	"github.com/alecthomas/chroma/v2/lexers"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
)

const chromaFormatter = "terminal16m"

// config builds glamour's style sheet from the palette.
func config(p Palette) gansi.StyleConfig {
	fg := func(token Token) gansi.StylePrimitive { return gansi.StylePrimitive{Color: hexOf(p.Color(token))} }
	line := func(s string) *string { return new(p.Fg(Border, s)) }
	heading := gansi.StyleBlock{StylePrimitive: bold(fg(Text))}
	label := gansi.StyleBlock{StylePrimitive: bold(fg(TextMuted))}

	cfg := gansi.StyleConfig{
		Document: gansi.StyleBlock{StylePrimitive: fg(Text)},
		BlockQuote: gansi.StyleBlock{
			StylePrimitive: fg(TextMuted), Indent: new(uint(1)), IndentToken: new(p.Fg(Border, BorderThin) + " "),
		},
		Heading: heading, H1: gansi.StyleBlock{StylePrimitive: bold(fg(AccentText))}, H2: heading,
		H3: label, H4: label, H5: label, H6: label,
		List: gansi.StyleList{StyleBlock: gansi.StyleBlock{StylePrimitive: fg(Text)}, LevelIndent: indent},
		// Glamour paints a list's marker in the text's colour; the marker carries its own.
		Item:        gansi.StylePrimitive{BlockPrefix: p.Fg(TextSubtle, Bullet) + " "},
		Enumeration: gansi.StylePrimitive{BlockPrefix: ". "},
		Task: gansi.StyleTask{
			Ticked:   p.Fg(AccentText, icon.Checked.String()) + " ",
			Unticked: p.Fg(TextSubtle, icon.Unchecked.String()) + " ",
		},
		Strong:         gansi.StylePrimitive{Bold: new(true)},
		Emph:           gansi.StylePrimitive{Italic: new(true)},
		Strikethrough:  gansi.StylePrimitive{CrossedOut: new(true)},
		HorizontalRule: gansi.StylePrimitive{Color: hexOf(p.Color(Border)), Format: "\n" + MixRule + "\n"},
		Link:           gansi.StylePrimitive{Color: hexOf(p.Color(TextMuted)), Format: "({{.text}})"},
		LinkText:       gansi.StylePrimitive{Color: hexOf(p.Color(AccentText)), Underline: new(true)},
		Code: gansi.StyleBlock{StylePrimitive: gansi.StylePrimitive{
			Color: hexOf(p.Color(Text)), BackgroundColor: hexOf(p.Color(Surface)), Prefix: codePad, Suffix: codePad,
		}},
		CodeBlock: gansi.StyleCodeBlock{
			StyleBlock: gansi.StyleBlock{StylePrimitive: fg(Text), Margin: new(uint(indent))},
			Theme:      chromaTheme(p),
		},
	}

	cfg.Table.ColumnSeparator = line(FrameVertical)
	cfg.Table.RowSeparator = line(FrameHorizontal)
	cfg.Table.CenterSeparator = line("┼")

	return cfg
}

// MixRule is Markdown's horizontal rule, stretched by the chat.
var MixRule = strings.Repeat(SectionSeparator, ruleWidth) //nolint:gochecknoglobals // a constant string

// chromaTheme registers the colours of code with chroma and returns the style's name.
func chromaTheme(p Palette) string {
	entries := chroma.StyleEntries{
		chroma.Text: p.Color(Text), chroma.Name: p.Color(Text),
		chroma.Comment: p.Color(TextMuted), chroma.CommentPreproc: p.Color(TextMuted),
		chroma.Keyword: p.Color(SyntaxKeyword), chroma.KeywordReserved: p.Color(SyntaxKeyword),
		chroma.KeywordNamespace: p.Color(SyntaxKeyword), chroma.KeywordType: p.Color(SyntaxType),
		chroma.Operator: p.Color(TextMuted), chroma.Punctuation: p.Color(TextMuted),
		chroma.NameBuiltin: p.Color(SyntaxFunction), chroma.NameFunction: p.Color(SyntaxFunction),
		chroma.NameClass:     p.Color(SyntaxType),
		chroma.LiteralNumber: p.Color(SyntaxNumber), chroma.LiteralString: p.Color(SyntaxString),
		chroma.GenericDeleted: p.Color(Danger), chroma.GenericInserted: p.Color(Success),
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

// Markdown renders Markdown in the screen's colours.
type Markdown struct {
	mu        sync.Mutex // guards colors and renderers; chroma's style registry is shared, so renders are serialised
	colors    Palette
	renderers map[int]*glamour.TermRenderer
	plain     map[int]*glamour.TermRenderer // RenderPlain's, which use no colours and survive theme changes
	lexers    map[string]chroma.Lexer       // by the language of a fence, nil for one chroma does not know
}

// Render returns src as styled lines wrapped at width, with surrounding blank lines trimmed.
func (m *Markdown) Render(p Palette, width int, src string) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.renderers == nil || !maps.Equal(m.colors, p) {
		m.colors = maps.Clone(p)
		m.renderers = map[int]*glamour.TermRenderer{}
	}

	// Laid out without a width, a table is as wide as its content and each item is one row to wrap under its text.
	free, err := m.renderAt(p, 0, src)
	if err != nil {
		return "", err
	}

	rows := strings.Split(free, "\n")

	if hasWideTable(rows, width) {
		fitted, err := m.renderAt(p, width, src)
		if err != nil {
			return "", err
		}

		rows = fitTables(rows, strings.Split(fitted, "\n"), width)
	}

	return strings.Join(wrapRows(rows, width), "\n"), nil
}

// Code returns source in the syntax colours of lang, one line per line of source. An unknown language stays plain.
func (m *Markdown) Code(p Palette, lang, source string) string {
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

	colours := chromastyles.Get(chromaTheme(p))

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
func (m *Markdown) renderAt(p Palette, width int, src string) (string, error) {
	renderer, ok := m.renderers[width]
	if !ok {
		var err error

		renderer, err = glamour.NewTermRenderer(
			glamour.WithStyles(config(p)),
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
