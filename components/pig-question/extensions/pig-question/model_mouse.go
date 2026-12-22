package pigquestion

// pointAt returns the tab or option at a cell.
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

// click acts as enter; on a multiple choice it toggles, as space.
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
