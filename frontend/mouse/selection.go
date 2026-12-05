package mouse

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/layout"
)

// Point is a screen cell.
type Point struct{ Row, Col int }

// Span is the cells [From, To) of one screen row.
type Span struct{ Row, From, To int }

// Cell is one grapheme of a row and the columns it covers; a wide rune has W 2.
type Cell struct {
	Text   string
	Col, W int
}

// Cells splits a row, ANSI sequences ignored, into its graphemes.
func Cells(line string) []Cell {
	var (
		cells []Cell
		state byte
		col   int
	)

	for line != "" {
		seq, width, n, next := ansi.DecodeSequence(line, state, nil)
		state = next
		line = line[n:]

		if width > 0 {
			cells = append(cells, Cell{Text: seq, Col: col, W: width})
			col += width
		}
	}

	return cells
}

// Clamp moves p into rect.
func Clamp(rect layout.Rect, p Point) Point {
	return Point{
		Row: min(max(p.Row, rect.Y), rect.Y+max(rect.H, 1)-1),
		Col: min(max(p.Col, rect.X), rect.X+max(rect.W, 1)-1),
	}
}

// Inside reports whether p lies in rect.
func Inside(rect layout.Rect, p Point) bool {
	return p.Row >= rect.Y && p.Row < rect.Y+rect.H && p.Col >= rect.X && p.Col < rect.X+rect.W
}

// Spans is the text selected from a to b, in reading order, confined to rect: the first row runs from its cell to the
// right edge, the last from the left edge through its cell, and rows between are whole.
func Spans(rect layout.Rect, a, b Point) []Span {
	if rect.W <= 0 || rect.H <= 0 {
		return nil
	}

	start, end := Clamp(rect, a), Clamp(rect, b)
	if start.Row > end.Row || (start.Row == end.Row && start.Col > end.Col) {
		start, end = end, start
	}

	right := rect.X + rect.W
	spans := make([]Span, 0, end.Row-start.Row+1)

	for row := start.Row; row <= end.Row; row++ {
		span := Span{Row: row, From: rect.X, To: right}

		if row == start.Row {
			span.From = start.Col
		}

		if row == end.Row {
			span.To = end.Col + 1
		}

		spans = append(spans, span)
	}

	return spans
}

// snap widens the columns [from, to) of cells to whole graphemes, keeping only what lies on text.
func snap(cells []Cell, from, to int) (start, end int, ok bool) {
	first, last := -1, -1

	for i, cell := range cells {
		if cell.Col < to && cell.Col+cell.W > from {
			if first < 0 {
				first = i
			}

			last = i
		}
	}

	if first < 0 {
		return 0, 0, false
	}

	return cells[first].Col, cells[last].Col + cells[last].W, true
}

// Text extracts the selected cells of rows, which are the lines of rect from rect.Y down, ANSI removed. Rows lose
// their trailing spaces.
func Text(rows []string, rect layout.Rect, spans []Span) string {
	out := make([]string, 0, len(spans))

	for _, span := range spans {
		var line string

		if i := span.Row - rect.Y; i >= 0 && i < len(rows) {
			line = rows[i]
		}

		cells := Cells(line)

		from, to, ok := snap(cells, span.From-rect.X, span.To-rect.X)
		if !ok {
			out = append(out, "")

			continue
		}

		var row strings.Builder

		for _, cell := range cells {
			if cell.Col >= from && cell.Col+cell.W <= to {
				_, _ = row.WriteString(cell.Text)
			}
		}

		out = append(out, strings.TrimRight(row.String(), " "))
	}

	return strings.Join(out, "\n")
}

// Highlight paints the part of line inside span with wrap, which receives the plain text of those cells. column is the
// screen column line starts at.
func Highlight(line string, column int, span Span, wrap func(string) string) string {
	from, to, ok := snap(Cells(line), span.From-column, span.To-column)
	if !ok {
		return line
	}

	width := ansi.StringWidth(line)

	return ansi.Cut(line, 0, from) + wrap(ansi.Strip(ansi.Cut(line, from, to))) + "\x1b[0m" + ansi.Cut(line, to, width)
}

type class int

const (
	space class = iota
	word
	other
)

func classOf(text string) class {
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			return space
		case unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_-./", r):
			return word
		default:
			return other
		}
	}

	return space
}

// WordAt is the run of like cells (word characters, spaces or punctuation) around column of line, as screen columns
// relative to the line's start.
func WordAt(line string, column int) (from, to int, ok bool) {
	cells := Cells(line)

	at := -1

	for i, cell := range cells {
		if column >= cell.Col && column < cell.Col+cell.W {
			at = i
		}
	}

	if at < 0 {
		return 0, 0, false
	}

	kind := classOf(cells[at].Text)
	first, last := at, at

	for first > 0 && classOf(cells[first-1].Text) == kind {
		first--
	}

	for last+1 < len(cells) && classOf(cells[last+1].Text) == kind {
		last++
	}

	return cells[first].Col, cells[last].Col + cells[last].W, true
}

// LineAt is the text of line without its surrounding spaces, as screen columns relative to the line's start.
func LineAt(line string) (from, to int, ok bool) {
	cells := Cells(line)

	first, last := -1, -1

	for i, cell := range cells {
		if classOf(cell.Text) == space {
			continue
		}

		if first < 0 {
			first = i
		}

		last = i
	}

	if first < 0 {
		return 0, 0, false
	}

	return cells[first].Col, cells[last].Col + cells[last].W, true
}
