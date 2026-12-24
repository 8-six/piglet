package style

// Wrapping of rendered Markdown, which glamour does without a hanging indent and with tables as wide as the text.

import (
	"regexp"
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"
)

var (
	// rowLead is what comes before a row's text: its quote bars, then its indent and list marker.
	rowLead = regexp.MustCompile(`^((?:` + BorderThin + ` )*)\s*(?:` + Bullet + ` |\d+\. |(?:[■□]|\[[x ]\]) )?`)
	// tableRule is the row under a table's header.
	tableRule = regexp.MustCompile(`^[\s` + BorderThin + `]*` + FrameHorizontal + `+(?:┼` + FrameHorizontal + `+)+\s*$`)
)

// wrapRows wraps each row at width; a row that continues starts under the text of the first one.
func wrapRows(rows []string, width int) []string {
	out := make([]string, 0, len(rows))

	for _, row := range rows {
		if ansi.StringWidth(row) <= width {
			out = append(out, row)

			continue
		}

		out = append(out, wrapRow(row, width)...)
	}

	return out
}

func wrapRow(row string, width int) []string {
	lead := rowLead.FindStringSubmatch(ansi.Strip(row))
	hang, quote := ansi.StringWidth(lead[0]), ansi.StringWidth(lead[1])

	if hang > width/2 { // a deeper indent leaves too little room
		hang, quote = 0, 0
	}

	rows := carryStyles(strings.Split(ansi.Wrap(ansi.TruncateLeft(row, hang, ""), max(1, width-hang), ""), "\n"))
	first := ansi.Truncate(row, hang, "")
	next := ansi.Truncate(row, quote, "") + strings.Repeat(" ", hang-quote)

	for i := range rows {
		if i == 0 {
			rows[i] = first + rows[i]
		} else {
			rows[i] = next + rows[i]
		}
	}

	return rows
}

// hasWideTable reports whether a table is wider than width.
func hasWideTable(rows []string, width int) bool {
	return slices.ContainsFunc(rows, func(row string) bool {
		return ansi.StringWidth(row) > width && tableRule.MatchString(ansi.Strip(row))
	})
}

// fitTables replaces the tables wider than width by the same ones of fitted, whose cells wrap.
func fitTables(rows, fitted []string, width int) []string {
	var out []string

	from, narrow := 0, tables(fitted)

	for i, t := range tables(rows) {
		if i >= len(narrow) || ansi.StringWidth(rows[t.rule]) <= width {
			continue
		}

		out = append(out, rows[from:t.from]...)
		out = append(out, fitted[narrow[i].from:narrow[i].to]...)
		from = t.to
	}

	return append(out, rows[from:]...)
}

// table is the rows of a table, to exclusive, and its rule.
type table struct{ from, rule, to int }

func tables(rows []string) []table {
	var out []table

	cells := func(i int) bool {
		plain := ansi.Strip(rows[i])

		return strings.Contains(strings.TrimPrefix(plain, rowLead.FindStringSubmatch(plain)[1]), FrameVertical)
	}

	for i, row := range rows {
		if !tableRule.MatchString(ansi.Strip(row)) {
			continue
		}

		t := table{from: i, rule: i, to: i + 1}
		for t.from > 0 && cells(t.from-1) {
			t.from--
		}

		for t.to < len(rows) && cells(t.to) {
			t.to++
		}

		out = append(out, t)
	}

	return out
}
