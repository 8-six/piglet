package crushask

import (
	"strings"

	"github.com/8-six/pig-crush/extensions/crush-shared/rowtext"
	"github.com/MichaelKinsy/PiG/extensions/sdk"
	"github.com/MichaelKinsy/PiG/extensions/sdk/tui"
)

// Theme tokens the dialog paints with.
const (
	tokenText    = "text"
	tokenMuted   = "muted"
	tokenDim     = "dim"
	tokenAccent  = "accent"
	tokenSuccess = "success"
	tokenBorder  = "border"
	tokenSelect  = "selectedBg"
	tokenCode    = "mdCodeBlock"
)

const (
	padCells    = 2 // a cell of padding on each side
	indentCells = 4 // option descriptions sit under the label
	tabCells    = 4 // a tab's padding and mark

	reviewRowsEach = 3 // question, answer and a blank row
	typeHint       = "Type something" + rowtext.GlyphEllipsis
)

// paint colours text with a theme token; the zero painter leaves it plain.
type paint func(token, text string, bg bool) string

func (p paint) fg(token, text string) string {
	if p == nil {
		return text
	}

	return p(token, text, false)
}

func (p paint) bold(token, text string) string {
	if p == nil || text == "" {
		return text
	}

	return "\x1b[1m" + p(token, text, false) + "\x1b[22m"
}

func (p paint) bg(token, text string) string {
	if p == nil {
		return text
	}

	return p(token, text, true)
}

// painter colours with the active theme; without a UI, or after the session was replaced, text stays plain.
func painter(ctx sdk.Context) (p paint) {
	defer func() {
		if recover() != nil {
			p = nil
		}
	}()

	if !ctx.HasUI() {
		return nil
	}

	theme := ctx.UITheme()

	return func(token, text string, bg bool) (out string) {
		defer func() {
			if recover() != nil { // an unknown token panics
				out = text
			}
		}()

		if text == "" {
			return text
		}

		if bg {
			return theme.Bg(token, text)
		}

		return theme.Fg(token, text)
	}
}

// view draws the model in width columns. The first row is the title: PiG gives an extension's overlay no title, so the
// frontend frames the rows as they come.
func (m *model) view(p paint, width int) []string {
	inner := max(width-padCells, 1)

	m.hits, m.tabSpans = map[int]hit{}, nil

	tabs, spans := m.tabLine(p, inner)
	rows := []string{title(p, "Questions", inner), "", tabs, ""}
	m.tabSpans = spans

	if m.review() {
		rows = append(rows, m.reviewRows(p, inner)...)

		rows = append(rows, footer(p, []hint{{enterKey, "submit"}, tabsHint(), dismissHint()}, inner)...)

		return pad(rows)
	}

	q := m.questions[m.tab]

	for _, line := range wrap(q.Question, inner) {
		rows = append(rows, p.bold(tokenText, line))
	}

	rows = append(rows, "")

	for i := range len(q.Options) + 1 {
		first := len(rows)
		rows = append(rows, m.optionRows(p, i, inner)...)

		for row := first; row < len(rows); row++ {
			m.hits[row] = hit{option: i}
		}
	}

	if c := m.cursor[m.tab]; c < len(q.Options) && q.Options[c].Preview != "" {
		rows = append(rows, "", p.fg(tokenMuted, "Preview"))

		for line := range strings.SplitSeq(strings.TrimRight(q.Options[c].Preview, "\n"), "\n") {
			characters := []rune(line)
			for len(characters) > inner {
				rows = append(rows, p.fg(tokenCode, string(characters[:inner])))
				characters = characters[inner:]
			}

			rows = append(rows, p.fg(tokenCode, string(characters)))
		}
	}

	rows = append(rows, "")
	rows = append(rows, footer(p, m.hints(), inner)...)

	return pad(rows)
}

func (m *model) hints() []hint {
	move := hint{"↑↓", "move"}

	switch {
	case m.typing:
		return []hint{{"type", "your answer"}, {enterKey, "done"}, {"esc", "back"}}
	case m.questions[m.tab].MultiSelect:
		return []hint{move, {"space", "toggle"}, {enterKey, "next"}, tabsHint(), dismissHint()}
	case len(m.questions) > 1:
		return []hint{move, {enterKey, "choose"}, tabsHint(), dismissHint()}
	default:
		return []hint{move, {enterKey, "choose"}, dismissHint()}
	}
}

// title is Crush's dialog title: the words, then diagonals up to width.
func title(p paint, text string, width int) string {
	fill := strings.Repeat(rowtext.GlyphDiagonal, max(width-len([]rune(text))-1, 0))

	return p.fg(tokenAccent, text) + " " + p.fg(tokenBorder, fill)
}

func pad(rows []string) []string {
	for i, row := range rows {
		rows[i] = " " + row
	}

	return rows
}

// tabLine is one tab per question, a check once answered, then Submit; the open one is highlighted. Headers are cut so
// the row fits. The spans are the cells of each tab, first cell and end, as the row is drawn (one cell short of the
// padded row).
func (m *model) tabLine(p paint, width int) (string, [][2]int) {
	if len(m.questions) == 1 {
		return p.fg(tokenAccent, rowtext.Cut(m.questions[0].Header, width)), nil
	}

	n := len(m.questions)
	room := max((width-len("Submit")-2-n-n*tabCells)/n, 1)
	parts := make([]string, 0, n+1)

	for i, q := range m.questions {
		parts = append(parts, m.tabLabel(p, i, rowtext.Cut(q.Header, room)))
	}

	parts = append(parts, m.tabLabel(p, n, "Submit"))

	spans := make([][2]int, len(parts))
	column := 0

	for i, part := range parts {
		spans[i] = [2]int{column, column + tui.VisibleWidth(part)}
		column = spans[i][1] + 1
	}

	return strings.Join(parts, " "), spans
}

// tabLabel is one tab's label, highlighted when it is open.
func (m *model) tabLabel(p paint, i int, label string) string {
	mark := ""

	switch {
	case i == len(m.questions):
	case m.answered(i):
		mark = p.fg(tokenSuccess, rowtext.GlyphDone+" ")
	default:
		mark = p.fg(tokenDim, rowtext.GlyphOff+" ")
	}

	if i == m.tab {
		return p.bg(tokenSelect, " "+mark+p.bold(tokenAccent, label)+" ")
	}

	return " " + mark + p.fg(tokenMuted, label) + " "
}

// optionRows draws row i of the open question: its glyph, label and description. The last row is the typed answer.
func (m *model) optionRows(p paint, i, width int) []string {
	q := m.questions[m.tab]
	focused, chosen := m.cursor[m.tab] == i, m.picked[m.tab][i]

	glyph := radio(q.MultiSelect, chosen)
	label, desc := typeHint, ""

	if i < len(q.Options) {
		label, desc = q.Options[i].Label, q.Options[i].Description
	} else if text := m.other[m.tab]; text != "" || (focused && m.typing) {
		label = text
	}

	if focused && m.typing && i == len(q.Options) {
		label += "▏"
	}

	glyphToken := tokenMuted
	if chosen {
		glyphToken = tokenSuccess
	}

	labels := labelLines(label, width-indentCells)
	line := "  " + p.fg(glyphToken, glyph) + " " + p.fg(tokenText, labels[0])

	if focused {
		line = p.fg(tokenAccent, rowtext.GlyphFocus) + " " + p.fg(glyphToken, glyph) + " " + p.bold(tokenAccent, labels[0])
	}

	described := wrap(desc, width-indentCells)
	rows := make([]string, 1, 1+len(described))
	rows[0] = line

	for _, text := range labels[1:] {
		rows = append(rows, strings.Repeat(" ", indentCells)+p.fg(tokenText, text))
	}

	for _, text := range described {
		rows = append(rows, strings.Repeat(" ", indentCells)+p.fg(tokenMuted, text))
	}

	return rows
}

func labelLines(label string, width int) []string {
	lines := wrap(label, max(1, width))
	if len(lines) == 0 {
		return []string{""}
	}

	return lines
}

func radio(multi, chosen bool) string {
	switch {
	case multi && chosen:
		return "☒"
	case multi:
		return "☐"
	case chosen:
		return rowtext.GlyphOn
	default:
		return rowtext.GlyphOff
	}
}

func (m *model) reviewRows(p paint, width int) []string {
	answers := m.answers()
	rows := make([]string, 0, len(answers)*reviewRowsEach)

	for _, a := range answers {
		rows = append(rows, p.bold(tokenText, rowtext.Cut(a.Question, width)))

		if choice := a.choice(); choice != "" {
			mark := p.fg(tokenSuccess, rowtext.GlyphCurrent+" ")
			rows = append(rows, "  "+mark+p.fg(tokenText, rowtext.Cut(choice, width-indentCells)))
		} else {
			rows = append(rows, "  "+p.fg(tokenDim, "not answered"))
		}

		rows = append(rows, "")
	}

	return rows
}

// wrap breaks text into lines of at most width runes at spaces; a word longer than a line is cut.
func wrap(text string, width int) []string {
	var lines []string

	line := ""

	for word := range strings.FieldsSeq(text) {
		for len([]rune(word)) > width {
			if line != "" {
				lines, line = append(lines, line), ""
			}

			r := []rune(word)
			lines, word = append(lines, string(r[:width])), string(r[width:])
		}

		switch {
		case line == "":
			line = word
		case len([]rune(line))+1+len([]rune(word)) <= width:
			line += " " + word
		default:
			lines, line = append(lines, line), word
		}
	}

	if line != "" {
		lines = append(lines, line)
	}

	return lines
}
