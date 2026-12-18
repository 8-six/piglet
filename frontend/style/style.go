// Package style maps Crush's colour tokens onto the active PiG theme and renders Markdown in them.
package style

import (
	"fmt"
	"hash/fnv"
	"maps"
	"math"
	"slices"
	"strings"
	"sync"

	"charm.land/glamour/v2"
	gansi "charm.land/glamour/v2/ansi"
	"charm.land/glamour/v2/styles"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/alecthomas/chroma/v2"
	chromastyles "github.com/alecthomas/chroma/v2/styles"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/format"
)

// Percent thresholds at which a limit turns to the warning and the error colour; Crush flags context use above 80.
const (
	WarnPercent = 80
	HotPercent  = 95
)

// LimitToken is the colour of a limit that is percent used: Accent below 80%, Warning from 80%, Error from 95%.
func LimitToken(percent float64) Token {
	switch {
	case percent >= HotPercent:
		return Error
	case percent >= WarnPercent:
		return Warning
	default:
		return Accent
	}
}

// Bar is width cells filled to percent in the token's colour over a dim track.
func Bar(p Palette, percent float64, width int, token Token) string {
	filled := min(width, max(0, int(percent/percentOf*float64(width)+rounding)))

	return p.Fg(token, strings.Repeat(BarFill, filled)) + p.Track(strings.Repeat(BarTrack, width-filled))
}

const (
	percentOf = 100
	rounding  = 0.5
)

// Compact writes a token count with format.Tokens: 950, 12.3k, 1.2M.
func Compact(n int) string { return format.Tokens(n) }

// Short writes a token count with format.Tokens: 842, 1.1k, 127.1k, 272k, 1.2M.
func Short(n int) string { return format.Tokens(n) }

// Percent writes a percentage with format.Percent: 47%, and <1% for a positive share under one.
func Percent(p float64) string { return format.Percent(p) }

// ruleWidth is the cells of a horizontal rule; indent the cells of list nesting and code block margin.
const (
	ruleWidth = 8
	indent    = 2
	codePad   = " " // the cell inline code keeps inside its background on each side
)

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

	if Mix {
		piMarkdown(&cfg, palette, fg)
	}

	return cfg
}

// piMarkdown gives Markdown Pi's own roles, as Pi draws it: headings in mdHeading, the first one underlined; bullets,
// numbers and task boxes in mdListBullet; inline code in mdCode; links in mdLink with their address after them in
// mdLinkUrl; quotes behind an mdQuoteBorder bar; tables and rules in mdHr, the rule across the whole text.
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

// MixRule is the horizontal rule Markdown draws in the mixed look; the chat stretches a row that holds only it across
// the text.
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

		return entry(theme.Colors[token])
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

	name := fmt.Sprintf("truffle-%x", hash.Sum64())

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

// ListCursor marks the selected row of a list: Crush's "▸", or Pi's "→" in the Pi look.
var ListCursor = map[bool]string{false: "▸", true: "→"}[PiTouch] //nolint:gochecknoglobals // prototype switch

// Glyphs Crush draws with: the single-purpose marker runes of the frontend, each named for the kind of thing it marks.
const (
	FocusMarker    = "›"
	FoldOpen       = "▾" // a section header's fold state: open
	FoldClosed     = "▸" // a section header's fold state: folded
	PreviousMarker = "‹"
	GitBehind      = "⇣"
	GitAhead       = "⇡"
	StatusDot      = "●" // a status, coloured by it, and the separator of the quota windows
	ToolSuccess    = StatusSuccessGlyph
	ToolError      = StatusFailedGlyph

	ModelIcon = "◇"
	Times     = "×" // the multiplication sign in the cost report
	Check     = StatusSuccessGlyph
	StarOn    = "★"
	StarOff   = "☆"
	Spinner   = "⋯"
	Arrow     = "→"
	ResetIcon = "↻" // before the time left to a quota window's reset

	Diagonal         = "╱"
	SectionSeparator = "─"
	Bullet           = "•"
	DetailSeparator  = "·"

	BorderThin = "│"

	ScrollbarThumb = "┃"
	ScrollbarTrack = "│"

	RadioOn  = StatusCurrentGlyph
	RadioOff = StatusPendingGlyph

	TodoDone       = StatusSuccessGlyph
	TodoPending    = StatusPendingGlyph
	TodoInProgress = StatusRunningGlyph

	SkillIcon   = "▲"
	Ellipsis    = "…"
	WarningIcon = StatusWarningGlyph
	ErrorIcon   = StatusFailedGlyph // before an LSP's error count, as WarningIcon before its warning count
	ImageIcon   = "▣"
	TextIcon    = "≡"
	Minus       = "−"
	EmDash      = "—"
	SwatchCell  = "■"

	ArrowUp   = "↑"
	ArrowDown = "↓"
	ArrowLeft = "←"

	TreeBranch = "├─ "
	TreeEnd    = "└─ "
	TreeRail   = "│  "

	// Cell is the one glyph of the Context map and its legend; categories differ by colour only.
	Cell = "█"

	// BarTrack is the glyph of the empty part of a bar and of a sparkline's padding.
	BarTrack = "░"

	// BarFill is the glyph of the filled part of a bar.
	BarFill = "█"

	// SparkLevels are the eight heights of a sparkline cell, lowest first.
	SparkLevels = "▁▂▃▄▅▆▇█"

	// SpinnerBars, SpinnerDots and SpinnerPulse are the frame sets of the working indicator's presets.
	SpinnerBars  = "▁▂▃▄▅▆▇"
	SpinnerDots  = "⠋⠙⠹⠸⠼⠴⠦⠧⠇⠏"
	SpinnerPulse = "⠋⠉⠙⠚⠒⠂⠂⠒⠲⠴⠤⠄⠄⠤⠠⠠⠤⠦⠖⠒⠐⠐⠒⠓⠋"

	// CylonHead is the bright cell of the working indicator's scanner.
	CylonHead = "█"

	// FrameTopLeft and the other Frame glyphs draw the rounded border of an overlay.
	FrameTopLeft     = "╭"
	FrameTopRight    = "╮"
	FrameBottomLeft  = "╰"
	FrameBottomRight = "╯"
	FrameHorizontal  = "─"
	FrameVertical    = "│"

	PromptFirst = " > "
	PromptMore  = "::: "
)

// Markdown renders Markdown in the theme's colours.
type Markdown struct {
	mu        sync.Mutex // guards colors and renderers; chroma's style registry is shared, so renders are serialised
	colors    map[string]string
	renderers map[int]*glamour.TermRenderer
	plain     map[int]*glamour.TermRenderer // RenderPlain's, which use no colours and survive theme changes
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

	renderer, ok := m.renderers[width]
	if !ok {
		var err error

		renderer, err = glamour.NewTermRenderer(
			glamour.WithStyles(config(theme)),
			glamour.WithWordWrap(width),
			glamour.WithChromaFormatter("terminal16m"),
		)
		if err != nil {
			return "", fmt.Errorf("markdown renderer at width %d: %w", width, err)
		}

		m.renderers[width] = renderer
	}

	return render(renderer, src)
}

// RenderPlain lays src out as Markdown in plain characters and no colours, wrapped at width, for text that is painted
// in one tone afterwards, such as reasoning.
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

// plainConfig is glamour's plain-character style without the marks it writes around emphasis and without the document
// margin, since the caller indents the text itself.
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

// Fg paints s in the token's colour; a token the theme leaves at the terminal's colour returns s unchanged.
func (p Palette) Fg(token Token, s string) string {
	rgb, ok := p.rgb(token)

	if s == "" {
		return s
	}

	if !ok {
		if _, dimmed := p[dimKey]; dimmed && recedes(token) {
			return "\x1b[2m" + s + "\x1b[22m"
		}

		return s
	}

	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[39m", rgb[0], rgb[1], rgb[2], s)
}

// Bg paints the background of s in the token's colour; a token the theme leaves at the terminal's colour returns s
// unchanged.
func (p Palette) Bg(token Token, s string) string {
	rgb, ok := p.rgb(token)
	if !ok || s == "" {
		return s
	}

	return fmt.Sprintf("\x1b[48;2;%d;%d;%dm%s\x1b[49m", rgb[0], rgb[1], rgb[2], s)
}

// Fill paints s as text on a background token; a theme that leaves the background at the terminal's colour (the system
// theme) gets reverse video instead, so the fill never vanishes.
func (p Palette) Fill(background, text Token, s string) string {
	if _, ok := p.rgb(background); !ok {
		if s == "" {
			return s
		}

		return "\x1b[7m" + s + "\x1b[27m"
	}

	return p.Bg(background, p.Fg(text, s))
}

// Bold is Fg in bold.
func (p Palette) Bold(token Token, s string) string {
	return Strong(p.Fg(token, s))
}

// Strong is s in bold, whatever colours it already carries; the one place the bold escape is written.
func Strong(s string) string {
	return "\x1b[1m" + s + "\x1b[22m"
}

// Struck is s with a line through it, for finished items; the one place the strike escape is written.
func Struck(s string) string {
	return "\x1b[9m" + s + "\x1b[29m"
}

func (p Palette) rgb(token Token) ([3]int, bool) {
	var rgb [3]int

	hex := p.Color(token)
	if hex == "" {
		return rgb, false
	}

	_, err := fmt.Sscanf(hex, "#%02x%02x%02x", &rgb[0], &rgb[1], &rgb[2])

	return rgb, err == nil
}

// Gradient paints s with a colour ramp from one token to another, one cell at a time; without both colours it falls
// back to the first token's plain paint.
func (p Palette) Gradient(from, to Token, s string) string {
	a, okA := p.rgb(from)
	b, okB := p.rgb(to)
	cells := []rune(s)

	if !okA || !okB || len(cells) == 0 {
		return p.Fg(from, s)
	}

	var out strings.Builder

	for i, cell := range cells {
		if cell == ' ' {
			_, _ = out.WriteRune(cell) // writes to a [strings.Builder] cannot fail

			continue
		}

		t := 0.0
		if len(cells) > 1 {
			t = float64(i) / float64(len(cells)-1)
		}

		fmt.Fprintf(&out, "\x1b[38;2;%d;%d;%dm%c", lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t), cell)
	}

	_, _ = out.WriteString("\x1b[39m") // writes to a [strings.Builder] cannot fail

	return out.String()
}

func lerp(from, to int, t float64) int {
	return from + int(math.Round(float64(to-from)*t))
}

// hoverShare is how far, in percent, a hovered token moves toward fgBase: enough to notice, not enough to read as
// another colour.
const hoverShare = 35

const percent = 100

// FgHover is Fg with the token's colour shifted toward fgBase (toward primary for fgBase itself), how a clickable thing
// looks under the pointer. A colour left at the terminal's paints as Fg does.
func (p Palette) FgHover(token Token, s string) string {
	target := FgBase
	if token == FgBase {
		target = Primary
	}

	from, okFrom := p.rgb(token)
	to, okTo := p.rgb(target)

	if !okFrom || !okTo || s == "" {
		return p.Fg(token, s)
	}

	var shifted [3]int

	for i := range shifted {
		shifted[i] = from[i] + (to[i]-from[i])*hoverShare/percent
	}

	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[39m", shifted[0], shifted[1], shifted[2], s)
}

// Mix paints s in the colour that is share percent of the way from one token to another; without both colours it paints
// as the first token does.
func (p Palette) Mix(from, to Token, share int, s string) string {
	a, okA := p.rgb(from)
	b, okB := p.rgb(to)

	if !okA || !okB || s == "" {
		return p.Fg(from, s)
	}

	t := float64(min(max(share, 0), percent)) / percent

	return fmt.Sprintf("\x1b[38;2;%d;%d;%dm%s\x1b[39m", lerp(a[0], b[0], t), lerp(a[1], b[1], t), lerp(a[2], b[2], t), s)
}

// dimKey marks a palette that has no colours to mix: its text tokens paint as dim (SGR 2) instead.
const dimKey Token = "~dim"

// recedeShare is how far, in percent, Recede moves each token toward the background: labels and rules far, accents and
// the base text less.
//
//nolint:gochecknoglobals,mnd // the table of shares
var recedeShare = map[Token]int{
	FgBase: 30, FgSubtle: 55, FgMoreSubtle: 62, FgMostSubtle: 70, Separator: 55, Primary: 50, Secondary: 50,
	Success: 30, Warning: 25, Error: 20, Info: 35,
}

func recedes(token Token) bool {
	switch token { //nolint:exhaustive // only text tokens
	case FgBase, FgSubtle, FgMoreSubtle, FgMostSubtle, Separator, Primary, Secondary:
		return true
	default:
		return false
	}
}

// Recede is the palette with its colours moved toward bgBase, so what it paints sits close to the background; the
// palette of a theme with no colours (system) paints its text tokens dim instead.
func (p Palette) Recede() Palette {
	bg, ok := p.rgb(BgBase)
	out := make(Palette, len(p)+1)

	if !ok {
		maps.Copy(out, p)
		out[dimKey] = "1"

		return out
	}

	for token, hex := range p {
		out[token] = hex

		share, shifts := recedeShare[token]
		if !shifts {
			continue
		}

		var from [3]int

		_, err := fmt.Sscanf(hex, "#%02x%02x%02x", &from[0], &from[1], &from[2])
		if err != nil {
			continue
		}

		t := float64(share) / percent

		out[token] = fmt.Sprintf("#%02x%02x%02x", lerp(from[0], bg[0], t), lerp(from[1], bg[1], t), lerp(from[2], bg[2], t))
	}

	return out
}

// Track paints the unfilled part of a bar: the separator colour, or dim where the theme has none.
func (p Palette) Track(s string) string {
	if _, ok := p.rgb(Separator); ok || s == "" {
		return p.Fg(Separator, s)
	}

	return "\x1b[2m" + s + "\x1b[22m"
}

// Swatch is one "■" per colour, each in its own "#rrggbb" (a colour that does not parse is skipped), for showing
// another theme's palette; the colours come from data, not from the active theme.
func Swatch(hexes []string) string {
	var b strings.Builder

	for _, hex := range hexes {
		var r, g, bl int

		_, err := fmt.Sscanf(hex, "#%02x%02x%02x", &r, &g, &bl)
		if err != nil {
			continue
		}

		fmt.Fprintf(&b, "\x1b[38;2;%d;%d;%dm"+SwatchCell+"\x1b[39m", r, g, bl)
	}

	return b.String()
}

// Scrollbar is the one scrollbar of the chat, the sidebar and every dialog: a window of View rows over Total rows,
// scrolled to Offset, drawn in a track of Track rows (View when zero).
type Scrollbar struct {
	Total, View, Offset int
	Track               int
}

const (
	quietThumbShare = 30 // how far the resting thumb is from the background toward the subtle text, in percent
	quietTrackShare = 14
	activeThumb     = 62
)

// Visible reports whether the content overflows the window, so a bar is needed.
func (b Scrollbar) Visible() bool { return b.View > 0 && b.Total > b.View && b.track() > 0 }

// Thumb is where the thumb starts in the track and how tall it is: proportional to the window, at least one row, and
// always inside the track, with the last offset reaching the bottom.
func (b Scrollbar) Thumb() (start, size int) {
	if !b.Visible() {
		return 0, 0
	}

	track := b.track()
	size = min(track, max(1, track*b.View/b.Total))
	room, limit := track-size, b.Total-b.View
	offset := min(max(b.Offset, 0), limit)

	if room > 0 {
		start = min(room, (offset*room+limit/2)/limit)
	}

	return start, size
}

// Cells are the bar's column, one cell per track row, or nil when nothing overflows.
func (b Scrollbar) Cells(p Palette, active bool) []string {
	if !b.Visible() {
		return nil
	}

	start, size := b.Thumb()
	cells := make([]string, b.track())

	for i := range cells {
		switch {
		case i >= start && i < start+size && active:
			cells[i] = p.quiet(activeThumb, ScrollbarThumb)
		case i >= start && i < start+size:
			cells[i] = p.quiet(quietThumbShare, ScrollbarThumb)
		case active:
			cells[i] = p.quiet(quietTrackShare, ScrollbarTrack)
		default:
			cells[i] = " "
		}
	}

	return cells
}

// quiet paints s a share percent of the way from the background to the subtle text; a palette without colours paints it
// dim.
func (p Palette) quiet(share int, s string) string {
	if _, ok := p.rgb(BgBase); !ok {
		return "\x1b[2m" + s + "\x1b[22m"
	}

	return p.Mix(BgBase, FgSubtle, share, s)
}

// Append joins a cell to the right of row, padding the row to width cells first so the bar always sits in one column.
func (b Scrollbar) Append(row string, width int, cell string) string {
	pad := max(0, width-ansi.StringWidth(row))

	return row + strings.Repeat(" ", pad) + "\x1b[0m" + cell
}

func (b Scrollbar) track() int {
	if b.Track > 0 {
		return b.Track
	}

	return b.View
}

// sparkLevels are the eight heights of a sparkline cell.
var sparkLevels = []rune(SparkLevels) //nolint:gochecknoglobals // the sparkline's eight levels

// Sparkline is width cells: the last samples on eight levels, scaled to the largest, newest at the right, over a dim
// track that fills the cells no sample reaches.
func Sparkline(p Palette, samples []float64, width int) string {
	if len(samples) > width {
		samples = samples[len(samples)-width:]
	}

	peak := 0.0
	for _, v := range samples {
		peak = max(peak, v)
	}

	out := make([]rune, len(samples))

	for i, v := range samples {
		level := 0
		if peak > 0 {
			level = min(len(sparkLevels)-1, int(v/peak*float64(len(sparkLevels))))
		}

		out[i] = sparkLevels[level]
	}

	return p.Track(strings.Repeat(BarTrack, width-len(out))) + p.Fg(Primary, string(out))
}

// Token is a Crush colour name.
type Token string

// Crush colour tokens. The design-pattern names are canonical; the older names stay aliases so existing screens and
// extensions keep compiling while they move to the canonical set.
const (
	Text        Token = "text"
	TextMuted   Token = "textMuted"
	TextSubtle  Token = "textSubtle"
	Accent      Token = "accent"
	Info        Token = "info"
	Success     Token = "success"
	Warning     Token = "warning"
	Error       Token = "error"
	Border      Token = "border"
	BorderFocus Token = "borderFocus"
	Surface     Token = "surface"
	SelBg       Token = "selBg"
	SelFg       Token = "selFg"
	Chip        Token = "chip"
	// UserBg is the background of a user message in the Pi look.
	UserBg Token = "userBg"

	Primary              = Accent
	Secondary            = Border
	FgBase               = Text
	FgSubtle             = TextMuted
	FgMoreSubtle         = TextSubtle
	FgMostSubtle   Token = "fgMostSubtle"
	OnPrimary      Token = "onPrimary"
	BgBase         Token = "bgBase"
	BgMostVisible        = SelBg
	BgLessVisible  Token = "bgLessVisible"
	BgLeastVisible       = Surface
	Separator      Token = "separator"

	SuccessMoreSubtle Token = "successMoreSubtle"
	SuccessMostSubtle Token = "successMostSubtle"
	Destructive             = Error
	DestructiveSubtle Token = "destructiveSubtle"
	WarningSubtle     Token = "warningSubtle"
	InfoMoreSubtle    Token = "infoMoreSubtle"
	InfoMostSubtle    Token = "infoMostSubtle"

	// DiffAdded, DiffRemoved and DiffContext colour the lines of a diff as PiG's tool cards do: added, removed, and the
	// unchanged context around them.
	DiffAdded   Token = "diffAdded"
	DiffRemoved Token = "diffRemoved"
	DiffContext Token = "diffContext"

	// ToolPendingBg and the tokens after it are Pi's own roles, used as Pi uses them in the mixed look: the tool cards'
	// backgrounds and text, and Markdown.
	ToolPendingBg     Token = "toolPendingBg"
	ToolSuccessBg     Token = "toolSuccessBg"
	ToolErrorBg       Token = "toolErrorBg"
	ToolTitle         Token = "toolTitle"
	ToolOutput        Token = "toolOutput"
	MdHeading         Token = "mdHeading"
	MdLink            Token = "mdLink"
	MdLinkURL         Token = "mdLinkUrl"
	MdCode            Token = "mdCode"
	MdCodeBlock       Token = "mdCodeBlock"
	MdCodeBlockBorder Token = "mdCodeBlockBorder"
	MdQuote           Token = "mdQuote"
	MdQuoteBorder     Token = "mdQuoteBorder"
	MdHr              Token = "mdHr"
	MdListBullet      Token = "mdListBullet"
)

// roles is the one place Crush tokens meet PiG theme tokens.
var roles = map[Token]string{ //nolint:gochecknoglobals // the one token table
	Text: "text", TextMuted: "muted", TextSubtle: "dim", FgMostSubtle: "dim", Accent: "accent",
	Info: "mdLink", Success: "success", Warning: "warning", Error: "error",
	Border: "border", BorderFocus: "borderAccent", Surface: "cardBg",
	SelBg: "selectedBg", SelFg: "text", Chip: "accent",
	OnPrimary: "pageBg", BgBase: "pageBg", BgLessVisible: "toolPendingBg", Separator: "borderMuted",
	SuccessMoreSubtle: "toolDiffAdded", SuccessMostSubtle: "toolSuccessBg",
	DestructiveSubtle: "toolErrorBg", WarningSubtle: "searchMatchBg",
	InfoMoreSubtle: "thinkingLow", InfoMostSubtle: "infoBg",
	UserBg:    "userMessageBg",
	DiffAdded: "toolDiffAdded", DiffRemoved: "toolDiffRemoved", DiffContext: "toolDiffContext",
	ToolPendingBg: "toolPendingBg", ToolSuccessBg: "toolSuccessBg", ToolErrorBg: "toolErrorBg",
	ToolTitle: "toolTitle", ToolOutput: "toolOutput", MdHeading: "mdHeading", MdLink: "mdLink", MdLinkURL: "mdLinkUrl",
	MdCode: "mdCode", MdCodeBlock: "mdCodeBlock", MdCodeBlockBorder: "mdCodeBlockBorder", MdQuote: "mdQuote",
	MdQuoteBorder: "mdQuoteBorder", MdHr: "mdHr", MdListBullet: "mdListBullet",
}

// Palette holds each Crush token as "#rrggbb". A token the theme leaves at the terminal's colour is absent.
type Palette map[Token]string

// Resolve builds the palette of a theme; a nil theme gives an empty palette.
func Resolve(theme *fe.Theme) Palette {
	if theme == nil {
		return Palette{}
	}

	return NewStyles(theme).Palette
}

// Color returns the token's "#rrggbb", or "" for the terminal's own colour.
func (p Palette) Color(token Token) string {
	return p[token]
}
