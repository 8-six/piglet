// Package pigquestion is the pig-question extension of truffle: the ask tool and its dialog.
package pigquestion

import (
	"errors"
	"fmt"
	"os"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
	"github.com/8-six/truffle/extensions/pig-kit/value"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
	"github.com/Pi-in-Go/PiG/extensions/sdk/tui"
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
)

const (
	padCells    = 2 // a cell of padding on each side
	indentCells = 4 // option descriptions sit under the label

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
	rows := []string{title(p, "Questions", inner), "", tabs, ""}
	m.tabSpans = spans

	if piLook && len(m.questions) == 1 { // one question needs no tab: its header only repeats the question
		rows = []string{title(p, "Question", inner), ""}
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
	move := hint{"↑/↓", "move"}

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

// piLook is Truffle's prototype Pi look (TRUFFLE_STYLE=pi): no diagonal fill and Pi's "→" focus. Not shipped.
//
//nolint:gochecknoglobals // prototype switch
var piLook = os.Getenv("TRUFFLE_STYLE") == "pi" || os.Getenv("TRUFFLE_STYLE") == "mix"

func focusGlyph() string {
	if piLook {
		return "→"
	}

	return rowtext.GlyphFocus
}

// title is Crush's dialog title: the words, then diagonals up to width.
func title(p paint, text string, width int) string {
	if piLook {
		return p.fg(tokenAccent, text)
	}

	fill := strings.Repeat(rowtext.GlyphDiagonal, max(width-len([]rune(text))-1, 0))

	return p.fg(tokenAccent, text) + " " + p.fg(tokenBorder, fill)
}

func pad(rows []string) []string {
	for i, row := range rows {
		rows[i] = " " + row
	}

	return rows
}

// tabLine is one tab per question, a check once answered, then Submit, drawn as the shared tabs component: the
// open tab is Accent and underlined, done tabs carry a check prefix, overflow shows the previous and next markers,
// and complete labels stay around the open tab.
func (m *model) tabLine(p paint, width int) (string, [][2]int) { //nolint:funlen,gocognit
	names := m.tabNames()
	spans := make([][2]int, len(names))

	if len(names) == 0 || width <= 0 {
		return "", spans
	}

	current := min(max(m.tab, 0), len(names)-1)
	start, end := tabWindow(names, width, current)

	var out strings.Builder

	column := 0
	write := func(text string) {
		_, _ = out.WriteString(text) // writes to a [strings.Builder] cannot fail
		column += tui.VisibleWidth(text)
	}

	control := func(label string, index int) {
		if column+2 > width {
			return
		}

		begin := column

		write(p.fg(tokenDim, label))

		spans[index] = [2]int{begin, column}

		write(" ")
	}

	if start > 0 {
		control("‹", start-1)
	}

	for i := start; i < end; i++ {
		reserve := 0
		if end < len(names) {
			reserve = 2
		}

		name := names[i]
		if i < len(m.questions) && m.answered(i) {
			name = rowtext.GlyphDone + " " + name
		}

		// The label carries no padding of its own, so the first tab's text lines up with the title and the question.
		label := tui.TruncateToWidth(name, max(0, width-column-reserve), rowtext.GlyphEllipsis, false)
		if i == current {
			label = p.underline(p.bold(tokenAccent, label))
		} else {
			label = p.fg(tokenMuted, label)
		}

		begin := column

		write(label)

		spans[i] = [2]int{begin, column}

		if column < width-reserve {
			write(tabGap)
		}
	}

	if end < len(names) {
		control("›", end)
	}

	return out.String(), spans
}

// tabGap is the blank run between two tabs; tabWindow's cost counts it.
const tabGap = "   "

// tabNames are the tab labels of the ask dialog: the question headers, then Submit when there is more than one.
func (m *model) tabNames() []string {
	if len(m.questions) == 1 {
		return []string{m.questions[0].Header}
	}

	names := make([]string, 0, len(m.questions)+1)
	for _, q := range m.questions {
		names = append(names, q.Header)
	}

	return append(names, "Submit")
}

// tabWindow is the inclusive range of tab indexes shown around current within width, keeping complete labels where
// they fit and leaving two cells for an overflow marker at either end.
func tabWindow(names []string, width, current int) (start, end int) {
	start, end = current, current+1

	cost := func(a, b int) int {
		n := 1
		if a > 0 {
			n += 2
		}

		if b < len(names) {
			n += 2
		}

		for i := a; i < b; i++ {
			n += tui.VisibleWidth(names[i]) + len("   ")
		}

		return n
	}

	for {
		if start > 0 && cost(start-1, end) <= width {
			start--

			continue
		}

		if end < len(names) && cost(start, end+1) <= width {
			end++

			continue
		}

		break
	}

	return start, end
}

// underline paints text underlined.
func (p paint) underline(text string) string {
	if p == nil || text == "" {
		return text
	}

	return "\x1b[4m" + text + "\x1b[24m"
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
		line = p.fg(tokenAccent, focusGlyph()) + " " + p.fg(glyphToken, glyph) + " " + p.bold(tokenAccent, labels[0])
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
		return rowtext.GlyphBoxOn
	case multi:
		return rowtext.GlyphBoxOff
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

// key is a key the screen acts on.
type key int

const (
	keyNone key = iota
	keyUp
	keyDown
	keyLeft
	keyRight
	keySpace
	keyEnter
	keyBackspace
	keyEscape
	keyText
)

// keyNames maps what the terminal sends to a model key, one list of matchers per key.
var keyNames = []struct { //nolint:gochecknoglobals // read-only table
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

// keyOf names terminal input for the model; printable text comes back as keyText with the text.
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

// screen is the overlay component: it draws the model and feeds it keys.
type screen struct {
	paint paint
	model *model
}

// Render draws the dialog rows at width.
func (s *screen) Render(width int) []string { return s.model.view(s.paint, width) }

// HandleInput applies a key; the overlay closes once answered or dismissed.
func (s *screen) HandleInput(data string) (sdk.RemoteComponentResult, error) {
	k, typed := keyOf(data)
	s.model.update(k, typed)

	return sdk.RemoteComponentResult{Done: s.model.done || s.model.cancelled}, nil
}

// HandleMouse takes the pointer events the frontend forwards over the dialog: a press focuses the row or tab under it
// (as the arrow keys do; tabs wait for the click), a click chooses it (as enter does) and the wheel moves the focus.
func (s *screen) HandleMouse(event sdk.MouseEvent) (sdk.RemoteComponentResult, error) {
	switch event.Type {
	case sdk.MousePress, sdk.MouseMove:
		s.model.press(event.Y, event.X)
	case sdk.MouseClick:
		if event.Button == sdk.MouseButtonLeft {
			s.model.click(event.Y, event.X)
		}
	case sdk.MouseWheel:
		s.model.wheel(event.WheelDelta)
	default:
	}

	return sdk.RemoteComponentResult{Done: s.model.done || s.model.cancelled}, nil
}

// model is the question screen's state.
type model struct {
	questions []question

	// tab is a question, or len(questions) for the review tab (only with two or more questions).
	tab int
	// cursor is the focused row per question; the last row is "Type something".
	cursor []int
	// picked is, per question, the options then the "Type something" row.
	picked [][]bool
	// other is the typed answer per question.
	other []string
	// typing is whether keys go to the focused question's typed answer.
	typing bool

	done, cancelled bool

	// hits maps a row of the last view (the leading pad cell excluded from columns) to the option it draws; tabSpans
	// are the cells of each tab on the tab row, tabRow.
	hits     map[int]hit
	tabSpans [][2]int
}

// tabRow is the row of the tab line in view.
const tabRow = 2

// hit is an option row of the open question.
type hit struct{ option int }

func newModel(questions []question) *model {
	m := &model{questions: questions, cursor: make([]int, len(questions)), other: make([]string, len(questions))}

	for _, q := range questions {
		m.picked = append(m.picked, make([]bool, len(q.Options)+1))
	}

	return m
}

func (m *model) review() bool { return len(m.questions) > 1 && m.tab == len(m.questions) }

func (m *model) tabs() int {
	if len(m.questions) > 1 {
		return len(m.questions) + 1
	}

	return 1
}

// update applies one key; typed is the text of a keyText.
func (m *model) update(k key, typed string) {
	if m.typing {
		m.updateTyping(k, typed)

		return
	}

	switch k { //nolint:exhaustive // the other keys do nothing here
	case keyEscape:
		m.cancelled = true
	case keyLeft:
		m.tab = (m.tab + m.tabs() - 1) % m.tabs()
	case keyRight:
		m.tab = (m.tab + 1) % m.tabs()
	case keyUp, keyDown:
		m.move(k)
	case keySpace:
		if !m.review() {
			m.space()
		}
	case keyEnter:
		m.enter()
	default:
	}
}

func (m *model) move(k key) {
	if m.review() {
		return
	}

	rows := len(m.questions[m.tab].Options) + 1
	step := 1

	if k == keyUp {
		step = rows - 1
	}

	m.cursor[m.tab] = (m.cursor[m.tab] + step) % rows
}

// space toggles the focused option of a multi-select, chooses it in a single one, or starts the typed answer.
func (m *model) space() {
	q, row := m.questions[m.tab], m.cursor[m.tab]

	switch {
	case row == len(q.Options) && !m.picked[m.tab][row]:
		m.typing = true
	case q.MultiSelect:
		m.picked[m.tab][row] = !m.picked[m.tab][row]
	default:
		m.choose(row)
		m.advance()
	}
}

// enter submits on the review tab; elsewhere it starts the typed answer, or settles the focused option and moves on.
func (m *model) enter() {
	if m.review() {
		m.done = true

		return
	}

	q, row := m.questions[m.tab], m.cursor[m.tab]

	switch {
	case row == len(q.Options):
		m.typing = true

		return
	case !q.MultiSelect:
		m.choose(row)
	case !m.answered(m.tab):
		m.picked[m.tab][row] = true
	default:
	}

	m.advance()
}

// choose makes row the only choice of the open question.
func (m *model) choose(row int) {
	clear(m.picked[m.tab])
	m.picked[m.tab][row] = true
}

// advance moves on after an answer: a lone question is submitted, otherwise the next tab opens.
func (m *model) advance() {
	if len(m.questions) == 1 {
		m.done = m.answered(0)

		return
	}

	m.tab++
}

func (m *model) updateTyping(k key, typed string) {
	i := m.tab
	row := len(m.questions[i].Options)

	switch k { //nolint:exhaustive // the other keys do nothing while typing
	case keyText:
		m.other[i] += typed
	case keySpace:
		m.other[i] += " "
	case keyBackspace:
		if r := []rune(m.other[i]); len(r) > 0 {
			m.other[i] = string(r[:len(r)-1])
		}
	case keyEscape:
		m.typing = false
	case keyEnter:
		m.typing = false

		if strings.TrimSpace(m.other[i]) == "" {
			m.picked[i][row] = false

			return
		}

		if m.questions[i].MultiSelect {
			m.picked[i][row] = true
		} else {
			m.choose(row)
		}

		m.advance()
	default:
	}
}

func (m *model) answered(i int) bool { return slices.Contains(m.picked[i], true) }

func (m *model) answers() []answer {
	out := make([]answer, 0, len(m.questions))

	for i, q := range m.questions {
		a := answer{Header: q.Header, Question: q.Question}

		for j, o := range q.Options {
			if m.picked[i][j] {
				a.Choices = append(a.Choices, o.Label)
			}
		}

		if m.picked[i][len(q.Options)] {
			a.Other = strings.TrimSpace(m.other[i])
		}

		out = append(out, a)
	}

	return out
}

// choice is the answer as one phrase: the labels, then the typed text.
func (a answer) choice() string {
	parts := slices.Clone(a.Choices)
	if a.Other != "" {
		parts = append(parts, a.Other)
	}

	return strings.Join(parts, ", ")
}

// result is the text the model reads.
func result(answers []answer) string {
	var b strings.Builder

	_, _ = b.WriteString("The user answered:\n") // writes to a [strings.Builder] cannot fail

	for _, a := range answers {
		choice := a.choice()
		if choice == "" {
			choice = "(no answer)"
		}

		_, _ = fmt.Fprintf(&b, "- %q: %s\n", a.Question, choice) // writes to a [strings.Builder] cannot fail
	}

	return strings.TrimRight(b.String(), "\n")
}

// pointAt is what a cell of the last view is: the tab at it, or the option row (tab is -1 then), and whether it is
// anything. Columns count from the first cell of the padded view.
func (m *model) pointAt(row, column int) (tab, option int, ok bool) {
	column-- // the view pads every row by a cell

	if row == tabRow {
		for i, span := range m.tabSpans {
			if column >= span[0] && column < span[1] {
				return i, -1, true
			}
		}

		return 0, 0, false
	}

	h, found := m.hits[row]

	return -1, h.option, found
}

// press moves focus to the option a press lands on, as the arrow keys do; tabs wait for the click.
func (m *model) press(row, column int) {
	if m.typing {
		return
	}

	tab, option, ok := m.pointAt(row, column)

	switch {
	case !ok, tab >= 0, m.review():
	default:
		m.cursor[m.tab] = option
	}
}

// click acts on what a click lands on as enter does; a click on an option of a multiple choice toggles it, as space
// does, and a click on the open Submit tab submits.
func (m *model) click(row, column int) {
	if m.typing {
		return
	}

	tab, option, ok := m.pointAt(row, column)

	switch {
	case !ok:
	case tab >= 0:
		if m.review() && tab == m.tab {
			m.done = true

			return
		}

		m.tab = tab
	case m.review():
	default:
		m.cursor[m.tab] = option

		if m.questions[m.tab].MultiSelect && option < len(m.questions[m.tab].Options) {
			m.space()
		} else {
			m.enter()
		}
	}
}

// wheel moves the focus by one row per call, down for a positive delta.
func (m *model) wheel(delta int) {
	switch {
	case m.typing, delta == 0:
	case delta > 0:
		m.move(keyDown)
	default:
		m.move(keyUp)
	}
}

// Extension is the factory PiG calls.
func Extension() *sdk.Extension {
	e := sdk.New("pig-question")
	e.RegisterTool(tool())

	return e
}

// hint is one footer pair: the key, then what it does.
type hint struct{ key, label string }

// footer draws the hints the way the frontend's shared dialog footer does: the key bold, its label dim, pairs joined by
// a dim bullet. A pair never splits; the pairs that do not fit go to the next row.
func footer(p paint, hints []hint, width int) []string {
	sep := " " + rowtext.GlyphBullet + " "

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
func tabsHint() hint    { return hint{"←→", "tabs"} }
func dismissHint() hint { return hint{"esc", "dismiss"} }

// Limits the tool's schema states and parse enforces.
const (
	maxQuestions = 4
	minOptions   = 2
	maxOptions   = 4
	maxHeader    = 16
	maxLabel     = 60
)

// option is one choice.
type option struct {
	Label       string `json:"label"`
	Description string `json:"description,omitempty"`
	// Preview is shown while the option is focused.
	Preview string `json:"preview,omitempty"`
}

// question is one question; a "Type something" row follows its options.
type question struct {
	Question    string   `json:"question"`
	Header      string   `json:"header"`
	Options     []option `json:"options"`
	MultiSelect bool     `json:"multiSelect,omitempty"`
}

// answer is what the user chose for one question.
type answer struct {
	Header   string `json:"header"`
	Question string `json:"question"`
	// Choices are the labels picked, in option order.
	Choices []string `json:"choices"`
	// Other is the typed answer, if any.
	Other string `json:"other,omitempty"`
}

// errArguments marks a bad ask call; the message after it names the problem for the model.
var errArguments = errors.New("invalid arguments")

// parse reads the tool's arguments and names the first problem, so the model can correct the call.
func parse(args map[string]any) ([]question, error) {
	raw := value.As[[]any](args["questions"])
	if len(raw) == 0 || len(raw) > maxQuestions {
		return nil, fmt.Errorf("%w: questions must hold 1 to %d questions", errArguments, maxQuestions)
	}

	questions := make([]question, 0, len(raw))

	for i, item := range raw {
		q, err := parseQuestion(value.As[map[string]any](item))
		if err != nil {
			return nil, fmt.Errorf("questions[%d]: %w", i, err)
		}

		questions = append(questions, q)
	}

	return questions, nil
}

func parseQuestion(fields map[string]any) (question, error) {
	q := question{
		Question: value.As[string](fields["question"]), Header: value.As[string](fields["header"]),
		MultiSelect: value.As[bool](fields["multiSelect"]),
	}

	if strings.TrimSpace(q.Question) == "" {
		return question{}, fmt.Errorf("%w: question is empty", errArguments)
	}

	if q.Header == "" || len([]rune(q.Header)) > maxHeader {
		return question{}, fmt.Errorf("%w: header must be 1 to %d characters", errArguments, maxHeader)
	}

	options := value.As[[]any](fields["options"])
	if len(options) < minOptions || len(options) > maxOptions {
		return question{}, fmt.Errorf("%w: options must hold %d to %d options", errArguments, minOptions, maxOptions)
	}

	for j, o := range options {
		fields := value.As[map[string]any](o)
		opt := option{
			Label: value.As[string](fields["label"]), Description: value.As[string](fields["description"]),
			Preview: value.As[string](fields["preview"]),
		}

		if opt.Label == "" || len([]rune(opt.Label)) > maxLabel {
			return question{}, fmt.Errorf("%w: options[%d].label must be 1 to %d characters", errArguments, j, maxLabel)
		}

		q.Options = append(q.Options, opt)
	}

	return q, nil
}

// tool is ask. Its arguments keep the shape of Claude Code's AskUserQuestion, which models are trained on.
func tool() sdk.ToolDefinition {
	option := map[string]any{
		keyType: typeObject,
		keyReq:  []any{"label", keyDesc},
		keyProps: map[string]any{
			"label":   bounded("The choice, 1-5 words", maxLabel),
			keyDesc:   text("What choosing it means: trade-offs, consequences"),
			"preview": text("Optional text shown while the option is focused: a snippet, a mockup"),
		},
	}

	question := map[string]any{
		keyType: typeObject,
		keyReq:  []any{"question", "header", "options"},
		keyProps: map[string]any{
			"question": text("The full question, ending with a question mark"),
			"header":   bounded("A short tab label: \"Auth method\"", maxHeader),
			"options": map[string]any{
				keyType: "array", "items": option, "minItems": minOptions, "maxItems": maxOptions,
				keyDesc: "2-4 distinct choices; a free-text row is added automatically",
			},
			"multiSelect": map[string]any{keyType: "boolean", "default": false, keyDesc: "Allow several choices"},
		},
	}

	return sdk.ToolDefinition{
		Name:          "ask",
		Label:         "Question",
		Description:   description,
		PromptSnippet: "Ask the user multiple-choice questions",
		PromptGuidelines: []string{
			"Use `ask` only for decisions that are the user's to make; " +
				"settle what the code or sensible defaults answer yourself.",
		},
		Parameters: sdk.Schema{
			keyType: typeObject,
			keyReq:  []any{"questions"},
			keyProps: map[string]any{
				"questions": map[string]any{keyType: "array", "items": question, "minItems": 1, "maxItems": maxQuestions},
			},
		},
		ExecutionMode: "sequential",
		Execute:       execute,
	}
}

// execute shows the questions and returns the answers; without an interactive UI it says to ask in chat.
func execute(ctx sdk.Context, params map[string]any) (any, error) {
	questions, err := parse(params)
	if err != nil {
		//nolint:nilerr // the model reads the problem in the result
		return sdk.ToolResult{Content: "ask: " + err.Error(), IsError: true}, nil
	}

	// In RPC mode Custom returns at once without showing anything, so the user could never answer.
	if !ctx.HasUI() || ctx.Mode() == "rpc" {
		return sdk.ToolResult{
			Content: "ask needs PiG's interactive terminal UI, which this session does not have; ask the user " +
				"in chat, or decide with sensible defaults and say which you chose.",
			IsError: true,
		}, nil
	}

	screen := &screen{paint: painter(ctx), model: newModel(questions)}

	_, err = ctx.Custom(screen, sdk.RemoteOverlayOptions{
		Overlay: true,
		OverlayOptions: &sdk.OverlayOptions{
			Width: sdk.OverlayPercent(fullWidth), Anchor: "bottom-center",
			Margin: &sdk.OverlayMargin{Left: 1, Right: 1},
		},
	})
	if err != nil {
		return nil, err //nolint:wrapcheck // PiG's own error
	}

	if !screen.model.done {
		return sdk.ToolResult{
			Content: "The user dismissed the questions without answering. Ask them in chat or continue with what you know.",
		}, nil
	}

	answers := screen.model.answers()

	return sdk.ToolResult{Content: result(answers), Details: map[string]any{"answers": answers}}, nil
}

const description = "Ask the user 1-4 multiple-choice questions when a decision is theirs to make: preferences, " +
	"ambiguous requirements, choices between approaches. Each question has 2-4 options; the user can also type " +
	"their own answer. Put a recommended option first and end its label with \"(Recommended)\"."

const fullWidth = 100

// Schema words used more than once.
const (
	typeObject = "object"
	typeString = "string"
	keyType    = "type"
	keyDesc    = "description"
	keyProps   = "properties"
	keyReq     = "required"
)

// text is a string property of the tool's schema.
func text(desc string) map[string]any {
	return map[string]any{keyType: typeString, keyDesc: desc}
}

// bounded is a string property with a longest length.
func bounded(desc string, longest int) map[string]any {
	return map[string]any{keyType: typeString, "maxLength": longest, keyDesc: desc}
}
