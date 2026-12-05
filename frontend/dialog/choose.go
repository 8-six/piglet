package dialog

import (
	"strconv"

	"github.com/8-six/pig-crush/frontend/style"
)

// Choice is a dialog of one filterable list the frontend owns, such as the model overlay.
type Choice struct {
	Title    string
	Rows     []Row
	Selected int
	// Filter is the filter row's text, with its cursor and selection.
	Filter Input
	Hints  []Hint
}

// Choose draws c as Crush's picker dialog. Its list is local like a tab dialog's: ListHit.Node is "" and each row's
// item id is its index.
func (m *Modal) Choose(palette style.Palette, id string, c Choice, columns, rows int) Block {
	ids := make([]string, len(c.Rows))
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}

	m.Query = &c.Filter

	return m.picker(palette, id, picker{
		ids: ids, title: c.Title, searchable: true, query: c.Filter.Text, rows: c.Rows, selected: c.Selected,
		hints: c.Hints,
	}, columns, rows)
}
