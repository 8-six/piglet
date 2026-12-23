package page

// Click acts on the cell at row and column of the last frame, and reports whether the screen closes: a tab opens, a key
// of the help line is pressed, and a row takes the focus. A second click on it, or one click on a row of a provider's
// page, acts as enter. A click on the title, which stands for one beside the
// screen, closes it unless a field has text.
func (p *Page) Click(row, column, count int) (closes bool) {
	if row == titleRow {
		return p.filter == "" && p.editing == nil
	}

	if row == p.helpRow {
		return p.clickHelp(column)
	}

	if row == tabsRow && p.opened == "" {
		p.clickTab(column)

		return false
	}

	index, ok := p.hits[row]
	if !ok || p.editing != nil {
		return false
	}

	at := &p.at[p.tab]
	if p.opened != "" {
		at = &p.action
	}

	again := *at == index && count > 1
	*at = index

	if again || p.opened != "" {
		p.Press(Enter, "")
	}

	return false
}

// Wheel moves the focus by one row, down for a positive delta, and stops at the ends.
func (p *Page) Wheel(delta int) {
	at, total := &p.at[p.tab], p.rows()
	if p.opened != "" {
		at, total = &p.action, actionCount
	}

	switch {
	case p.editing != nil:
	case delta > 0:
		*at = step(Down, *at, total, 1)
	case delta < 0:
		*at = step(Up, *at, total, 1)
	default:
	}
}

// clickTab opens the tab at column.
func (p *Page) clickTab(column int) {
	for i, span := range p.spans {
		if column >= span[0] && column < span[1] {
			p.tab, p.editing = i, nil
		}
	}
}
