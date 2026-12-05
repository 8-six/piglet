package crushask

import (
	"slices"
	"strings"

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
	dialogWidth = 68 // columns of the dialog, border excluded
	padCells    = 2  // a cell of padding on each side
	indentCells = 4  // option descriptions sit under the label
	tabCells    = 4  // a tab's padding and mark
	minHeader   = 3  // the least of a header a tab keeps

	reviewRowsEach = 3 // question, answer and a blank row
	typeHint       = "Type something…"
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

		return pad(append(rows, p.fg(tokenDim, "enter submit • ←→ tabs • esc dismiss")))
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
			rows = append(rows, p.fg(tokenCode, cut(line, inner)))
		}
	}

	return pad(append(rows, "", p.fg(tokenDim, m.hints())))
}

func (m *model) hints() string {
	switch {
	case m.typing:
		return "type your answer • enter done • esc back"
	case m.questions[m.tab].MultiSelect:
		return "↑↓ move • space toggle • enter next • ←→ tabs • esc dismiss"
	case len(m.questions) > 1:
		return "↑↓ move • enter choose • ←→ tabs • esc dismiss"
	default:
		return "↑↓ move • enter choose • esc dismiss"
	}
}

// title is Crush's dialog title: the words, then diagonals up to width.
func title(p paint, text string, width int) string {
	return p.fg(tokenAccent, text) + " " + p.fg(tokenBorder, strings.Repeat("╱", max(width-len([]rune(text))-1, 0)))
}

func pad(rows []string) []string {
	for i, row := range rows {
		rows[i] = " " + row
	}

	return rows
}

// tabLine is one tab per question, a check once answered, then Submit; the open one is highlighted. Headers are cut
// so the row fits. The spans are the cells of each tab, first cell and end, as the row is drawn (one cell short of the
// padded row).
func (m *model) tabLine(p paint, width int) (string, [][2]int) {
	if len(m.questions) == 1 {
		return p.fg(tokenAccent, m.questions[0].Header), nil
	}

	n := len(m.questions)
	room := max((width-len("Submit")-(n+1)*tabCells)/n, minHeader)
	parts := make([]string, 0, n+1)

	for i, q := range m.questions {
		parts = append(parts, m.tabLabel(p, i, cut(q.Header, room)))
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
		mark = p.fg(tokenSuccess, "✓ ")
	default:
		mark = p.fg(tokenDim, "○ ")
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

	label = cut(label, width-indentCells)
	line := "  " + p.fg(glyphToken, glyph) + " " + p.fg(tokenText, label)

	if focused {
		line = p.fg(tokenAccent, "▸") + " " + p.fg(glyphToken, glyph) + " " + p.bold(tokenAccent, label)
	}

	described := wrap(desc, width-indentCells)
	rows := make([]string, 1, 1+len(described))
	rows[0] = line

	for _, text := range described {
		rows = append(rows, strings.Repeat(" ", indentCells)+p.fg(tokenMuted, text))
	}

	return rows
}

func radio(multi, chosen bool) string {
	switch {
	case multi && chosen:
		return "☒"
	case multi:
		return "☐"
	case chosen:
		return "●"
	default:
		return "○"
	}
}

func (m *model) reviewRows(p paint, width int) []string {
	answers := m.answers()
	rows := make([]string, 0, len(answers)*reviewRowsEach)

	for _, a := range answers {
		rows = append(rows, p.bold(tokenText, cut(a.Question, width)))

		if choice := a.choice(); choice != "" {
			rows = append(rows, "  "+p.fg(tokenSuccess, "→ ")+p.fg(tokenText, cut(choice, width-indentCells)))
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

// cut shortens text to width runes, ending in an ellipsis when it was cut.
func cut(text string, width int) string {
	r := []rune(text)
	if len(r) <= width {
		return text
	}

	return string(r[:max(width-1, 0)]) + "…"
}

// keyNames maps what the terminal sends to a model key, one list of matchers per key.
//
//nolint:gochecknoglobals // read-only table
var keyNames = []struct {
	key     key
	matches []string
}{
	{keyUp, []string{tui.Key.Up}},
	{keyDown, []string{tui.Key.Down}},
	{keyLeft, []string{tui.Key.Left, tui.Key.Shift(tui.Key.Tab)}},
	{keyRight, []string{tui.Key.Right, tui.Key.Tab}},
	{keySpace, []string{tui.Key.Space}},
	{keyEnter, []string{tui.Key.Enter}},
	{keyBackspace, []string{tui.Key.Backspace}},
	{keyEscape, []string{tui.Key.Escape, tui.Key.Ctrl("c")}},
}

// keyOf names terminal input for the model; printable text comes back as keyText with the text. Mouse reports are
// ignored: the frontend swallows them before they reach an overlay.
func keyOf(data string) (key, string) {
	for _, name := range keyNames {
		if slices.ContainsFunc(name.matches, func(id string) bool { return tui.MatchesKey(data, id) }) {
			return name.key, ""
		}
	}

	if data != "" && data[0] >= 0x20 && data[0] != 0x7f {
		return keyText, data
	}

	return keyNone, ""
}
