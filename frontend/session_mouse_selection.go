package frontend

import (
	"strings"
	"unicode"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/layout"
)

// mousePoint is a screen cell.
type mousePoint struct{ Row, Col int }

// mouseSpan is the cells [From, To) of one screen row.
type mouseSpan struct{ Row, From, To int }

// mouseCell is one grapheme of a row and the columns it covers; a wide rune has W 2.
type mouseCell struct {
	Text   string
	Col, W int
}

// mouseCells splits a row, ANSI sequences ignored, into its graphemes.
func mouseCells(line string) []mouseCell {
	var (
		cells []mouseCell
		state byte
		col   int
	)

	for line != "" {
		seq, width, n, next := ansi.DecodeSequence(line, state, nil)
		state = next
		line = line[n:]

		if width > 0 {
			cells = append(cells, mouseCell{Text: seq, Col: col, W: width})
			col += width
		}
	}

	return cells
}

// mouseClamp moves p into rect.
func mouseClamp(rect layout.Rect, p mousePoint) mousePoint {
	return mousePoint{
		Row: min(max(p.Row, rect.Y), rect.Y+max(rect.H, 1)-1),
		Col: min(max(p.Col, rect.X), rect.X+max(rect.W, 1)-1),
	}
}

// mouseInside reports whether p lies in rect.
func mouseInside(rect layout.Rect, p mousePoint) bool {
	return p.Row >= rect.Y && p.Row < rect.Y+rect.H && p.Col >= rect.X && p.Col < rect.X+rect.W
}

// mouseSpans is the text selected from a to b, in reading order, confined to rect: the first row runs from its cell to
// the right edge, the last from the left edge through its cell, and rows between are whole.
func mouseSpans(rect layout.Rect, a, b mousePoint) []mouseSpan {
	if rect.W <= 0 || rect.H <= 0 {
		return nil
	}

	start, end := mouseClamp(rect, a), mouseClamp(rect, b)
	if start.Row > end.Row || (start.Row == end.Row && start.Col > end.Col) {
		start, end = end, start
	}

	right := rect.X + rect.W
	spans := make([]mouseSpan, 0, end.Row-start.Row+1)

	for row := start.Row; row <= end.Row; row++ {
		span := mouseSpan{Row: row, From: rect.X, To: right}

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

// mouseSnap widens the columns [from, to) of cells to whole graphemes, keeping only what lies on text.
func mouseSnap(cells []mouseCell, from, to int) (start, end int, ok bool) {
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

// mouseText extracts the selected cells of rows, which are the lines of rect from rect.Y down, ANSI removed. Rows lose
// their trailing spaces.
func mouseText(rows []string, rect layout.Rect, spans []mouseSpan) string {
	out := make([]string, 0, len(spans))

	for _, span := range spans {
		var line string

		if i := span.Row - rect.Y; i >= 0 && i < len(rows) {
			line = rows[i]
		}

		cells := mouseCells(line)

		from, to, ok := mouseSnap(cells, span.From-rect.X, span.To-rect.X)
		if !ok {
			out = append(out, "")

			continue
		}

		var row strings.Builder

		for _, cell := range cells {
			if cell.Col >= from && cell.Col+cell.W <= to {
				_, _ = row.WriteString(cell.Text) // writes to a [strings.Builder] cannot fail
			}
		}

		out = append(out, strings.TrimRight(row.String(), " "))
	}

	return strings.Join(out, "\n")
}

// mouseHighlight paints the part of line inside span with wrap, which receives the plain text of those cells. column is
// the screen column line starts at.
func mouseHighlight(line string, column int, span mouseSpan, wrap func(string) string) string {
	from, to, ok := mouseSnap(mouseCells(line), span.From-column, span.To-column)
	if !ok {
		return line
	}

	width := ansi.StringWidth(line)

	return ansi.Cut(line, 0, from) + wrap(ansi.Strip(ansi.Cut(line, from, to))) + "\x1b[0m" + ansi.Cut(line, to, width)
}

type mouseClass int

const (
	mouseSpace mouseClass = iota
	mouseWord
	mouseOther
)

func mouseClassOf(text string) mouseClass {
	for _, r := range text {
		switch {
		case unicode.IsSpace(r):
			return mouseSpace
		case unicode.IsLetter(r) || unicode.IsDigit(r) || strings.ContainsRune("_-./", r):
			return mouseWord
		default:
			return mouseOther
		}
	}

	return mouseSpace
}

// mouseWordAt is the run of like cells (mouseWord characters, spaces or punctuation) around column of line, as screen
// columns relative to the line's start.
func mouseWordAt(line string, column int) (from, to int, ok bool) {
	cells := mouseCells(line)

	at := -1

	for i, cell := range cells {
		if column >= cell.Col && column < cell.Col+cell.W {
			at = i
		}
	}

	if at < 0 {
		return 0, 0, false
	}

	kind := mouseClassOf(cells[at].Text)
	first, last := at, at

	for first > 0 && mouseClassOf(cells[first-1].Text) == kind {
		first--
	}

	for last+1 < len(cells) && mouseClassOf(cells[last+1].Text) == kind {
		last++
	}

	return cells[first].Col, cells[last].Col + cells[last].W, true
}

// mouseLineAt is the text of line without its surrounding spaces, as screen columns relative to the line's start.
func mouseLineAt(line string) (from, to int, ok bool) {
	cells := mouseCells(line)

	first, last := -1, -1

	for i, cell := range cells {
		if mouseClassOf(cell.Text) == mouseSpace {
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
