package pigquestion

import (
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// Theme tokens the dialog paints with.
const (
	tokenText    = "text"
	tokenMuted   = "muted"
	tokenDim     = "dim"
	tokenAccent  = "accent"
	tokenSuccess = "success"
	tokenBorder  = "border"
	tokenCode    = "mdCodeBlock"

	tokenSelected = "selectedBg"
)

const (
	sideCells   = 2 // of padding on each side of the rows
	padCells    = 7 // both sides, and the frame a frontend draws around the dialog
	cursorCells = 2 // the cursor and the blank after it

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

// view draws the model in width columns.
func (m *model) view(p paint, width int) []string {
	inner := max(width-padCells, 1)

	m.hits, m.tabSpans = map[int]hit{}, nil

	tabs, spans := m.tabLine(p, inner)
	rows := []string{title(p, "Questions"), "", tabs, ""}
	m.tabSpans = spans

	if len(m.questions) == 1 { // one question needs no tab: its header only repeats the question
		rows = []string{title(p, "Question"), ""}
		m.tabSpans = nil
	}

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
	move := hint{"↑/↓", "choose"}
	answer := hint{"1-" + strconv.Itoa(len(m.questions[m.tab].Options)+1), "answer"}

	switch {
	case m.typing:
		return []hint{{"type", "your answer"}, {enterKey, "done"}, {"esc", "back"}}
	case m.questions[m.tab].MultiSelect:
		return []hint{answer, move, {"space", "toggle"}, {enterKey, "next"}, tabsHint(), dismissHint()}
	case len(m.questions) > 1:
		return []hint{answer, move, {enterKey, "select"}, tabsHint(), dismissHint()}
	default:
		return []hint{answer, move, {enterKey, "select"}, dismissHint()}
	}
}

// title is the dialog's title in the accent.
func title(p paint, text string) string {
	return p.fg(tokenAccent, text)
}

func pad(rows []string) []string {
	for i, row := range rows {
		rows[i] = strings.Repeat(" ", sideCells) + row
	}

	return rows
}

// underline paints text underlined.
func (p paint) underline(text string) string {
	if p == nil || text == "" {
		return text
	}

	return "\x1b[4m" + text + "\x1b[24m"
}

// band is the focused row, on the colour of a selected row across width.
func (p paint) band(text string, width int) string {
	if p == nil {
		return text
	}

	text += strings.Repeat(" ", max(0, width-utf8.RuneCountInString(text)))

	return p(tokenSelected, p(tokenText, text, false), true)
}

// optionRows draws row i of the open question: its glyph, label and description. The last row is the typed answer.
func (m *model) optionRows(p paint, i, width int) []string {
	q := m.questions[m.tab]
	focused, chosen := m.cursor[m.tab] == i, m.picked[m.tab][i]

	label, desc := typeHint, ""

	if i < len(q.Options) {
		label, desc = q.Options[i].Label, q.Options[i].Description
	} else if text := m.other[m.tab]; text != "" || (focused && m.typing) {
		label = text
	}

	if focused && m.typing && i == len(q.Options) {
		label += "▏"
	}

	box, done := marks(q.MultiSelect, chosen)

	token := tokenMuted
	if chosen {
		token = tokenAccent
	}

	number := strconv.Itoa(i+1) + ". "
	indent := strings.Repeat(" ", cursorCells+utf8.RuneCountInString(box)+len(number))
	labels := labelLines(label, width-len(indent)-utf8.RuneCountInString(done))
	line := strings.Repeat(" ", cursorCells) + p.fg(token, box) + p.fg(tokenText, number+labels[0]) + p.fg(token, done)

	if focused {
		line = p.band(icon.Cursor.Lead()+box+number+labels[0]+done, width)
	}

	described := wrap(desc, width-len(indent))
	rows := make([]string, 1, 1+len(described))
	rows[0] = line

	for _, text := range labels[1:] {
		rows = append(rows, indent+p.fg(tokenText, text))
	}

	for _, text := range described {
		rows = append(rows, indent+p.fg(tokenMuted, text))
	}

	return rows
}

// marks are the box before an option of a multiple choice and the check after the answer of a single one, which shows
// when the user comes back to the question.
func marks(multiple, chosen bool) (box, done string) {
	switch {
	case multiple && chosen:
		return icon.Checked.Lead(), ""
	case multiple:
		return icon.Unchecked.Lead(), ""
	case chosen:
		return "", " " + icon.Done.String()
	default:
		return "", ""
	}
}

func labelLines(label string, width int) []string {
	lines := wrap(label, max(1, width))
	if len(lines) == 0 {
		return []string{""}
	}

	return lines
}

func (m *model) reviewRows(p paint, width int) []string {
	answers := m.answers()
	rows := make([]string, 0, len(answers)*reviewRowsEach)

	for _, a := range answers {
		rows = append(rows, p.bold(tokenText, rowtext.Cut(a.Question, width)))

		if choice := a.choice(); choice != "" {
			rows = append(rows, "  "+p.fg(tokenText, rowtext.Cut(choice, width-cursorCells)))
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

// hint is one footer pair: the key, then what it does.
type hint struct{ key, label string }

// footer draws key hints like the frontend's dialogs, wrapping between pairs.
func footer(p paint, hints []hint, width int) []string {
	sep := " " + rowtext.GlyphSeparator + " "

	var rows []string

	parts, used := make([]string, 0, len(hints)), 0

	for _, h := range hints {
		need := utf8.RuneCountInString(h.key + " " + h.label)
		if len(parts) > 0 && used+utf8.RuneCountInString(sep)+need > width {
			rows = append(rows, strings.Join(parts, p.fg(tokenDim, sep)))
			parts, used = parts[:0:0], 0
		}

		if len(parts) > 0 {
			used += utf8.RuneCountInString(sep)
		}

		parts = append(parts, p.bold(tokenMuted, h.key)+" "+p.fg(tokenMuted, h.label))
		used += need
	}

	if len(parts) > 0 {
		rows = append(rows, strings.Join(parts, p.fg(tokenDim, sep)))
	}

	return rows
}

// enterKey is the enter key's footer name.
const enterKey = "enter"

// The hints several footers share.
func tabsHint() hint { return hint{"←/→", "tabs"} }

func dismissHint() hint { return hint{"esc", "cancel"} }
