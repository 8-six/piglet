package pigquestion

import (
	"slices"
	"strings"
)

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
