package editor

import (
	"strings"
	"unicode"
	"unicode/utf16"

	"github.com/charmbracelet/x/ansi"
)

// class is what a rune counts as when the cursor jumps by a word.
type class int

const (
	space class = iota
	word
	punct
)

func classOf(r rune) class {
	switch {
	case unicode.IsSpace(r):
		return space
	case unicode.IsLetter(r), unicode.IsDigit(r), r == '_':
		return word
	default:
		return punct
	}
}

// WordStart is where the word before offset begins.
func WordStart(text []rune, offset int) int {
	i := min(max(offset, 0), len(text))

	for i > 0 && classOf(text[i-1]) == space {
		i--
	}

	if i == 0 {
		return 0
	}

	kind := classOf(text[i-1])
	for i > 0 && classOf(text[i-1]) == kind {
		i--
	}

	return i
}

// WordEnd is the offset (in runes) where the word after offset ends.
func WordEnd(text []rune, offset int) int {
	i := min(max(offset, 0), len(text))

	for i < len(text) && classOf(text[i]) == space {
		i++
	}

	if i == len(text) {
		return i
	}

	kind := classOf(text[i])
	for i < len(text) && classOf(text[i]) == kind {
		i++
	}

	return i
}

// MinTextRows is the text area's least height, and ShortTextRows its least on a terminal with few rows.
const (
	MinTextRows   = 3
	ShortTextRows = 1
)

// MaxTextRows is the tallest the text area grows before it scrolls.
const MaxTextRows = 15

// Layout is the text soft-wrapped to a width, with the cursor's place in it.
type Layout struct {
	Rows []string
	// Starts is the UTF-16 offset of each row's first character.
	Starts []int
	// Atoms splits each row into plain runs and image blocks, for painting.
	Atoms [][]Atom
	// CursorRow and CursorCol are counted in rows and cells.
	CursorRow, CursorCol int
}

// Atom is a plain run of a row or one image block; Start is its UTF-16 offset.
type Atom struct {
	Text  string
	Start int
	// Block is set for an image block, whose Text is its label.
	Block *Block
}

// Wrap breaks text into rows of at most width cells; cursor is a UTF-16 offset into text.
func Wrap(text string, cursor, width int) Layout { return layOut(text, cursor, width, nil) }

// WrapBlocks is Wrap with each image path drawn as one block of its label's width.
func WrapBlocks(text string, cursor, width int) Layout {
	return layOut(text, cursor, width, Blocks(text))
}

func layOut(text string, cursor, width int, found []Block) Layout {
	width = max(1, width)
	lay := Layout{}
	offset := 0

	for line := range strings.SplitSeq(text, "\n") {
		runes := []rune(line)
		lay.addLine(runes, offset, cursor, width, found)
		offset += units(runes) + 1
	}

	return lay
}

// lineWriter collects one row: its text, its atoms and its width.
type lineWriter struct {
	row    strings.Builder
	plain  strings.Builder
	atoms  []Atom
	start  int // unit offset of the row's first character
	plainS int // unit offset of the plain run
	width  int
}

func (w *lineWriter) endPlain() {
	if w.plain.Len() > 0 {
		w.atoms = append(w.atoms, Atom{Text: w.plain.String(), Start: w.plainS})
		w.plain.Reset()
	}
}

func (l *Layout) addLine(runes []rune, start, cursor, width int, blocks []Block) {
	w := &lineWriter{start: start, plainS: start}
	offset := start

	flush := func() {
		w.endPlain()
		l.Rows = append(l.Rows, w.row.String())
		l.Starts = append(l.Starts, w.start)
		l.Atoms = append(l.Atoms, w.atoms)

		w.row.Reset()

		w.atoms, w.width, w.start, w.plainS = nil, 0, offset, offset
	}

	cells := lineCells(blocks, start, runes)
	starts := rowStarts(cells, width)

	for i, c := range cells {
		if len(starts) > 0 && i == starts[0] {
			flush()

			starts = starts[1:]
		}

		if offset == cursor || (c.block != nil && cursor > offset && cursor < offset+c.units) {
			l.CursorRow, l.CursorCol = len(l.Rows), w.width
		}

		w.put(c, offset)

		offset += c.units
	}

	if offset == cursor {
		if w.width >= width {
			flush()
		}

		l.CursorRow, l.CursorCol = len(l.Rows), w.width
	}

	w.endPlain()

	l.Rows = append(l.Rows, w.row.String())
	l.Starts = append(l.Starts, w.start)
	l.Atoms = append(l.Atoms, w.atoms)
}

// cell is the next thing a row takes: one rune or one image block.
type cell struct {
	text         string
	cells        int // display width
	runes, units int
	block        *Block
}

func lineCells(blocks []Block, start int, runes []rune) []cell {
	cells := make([]cell, 0, len(runes))

	for i := 0; i < len(runes); {
		c := nextCell(blocks, start, runes, i)
		cells = append(cells, c)
		i += c.runes
	}

	return cells
}

// rowStarts are the cells that start a further row, by the rule of PiG's editor, whose up and down keys count the same
// rows: a row ends after the last blank that fits, or anywhere in a word that is wider than a row.
func rowStarts(cells []cell, width int) []int {
	var starts []int

	blank := func(c cell) bool { return c.block == nil && strings.TrimSpace(c.text) == "" }
	from, used := 0, 0
	after, before := -1, 0 // the cell after the last blank, and the cells up to it

	for i, c := range cells {
		if used+c.cells > width {
			if after >= 0 && used-before+c.cells <= width {
				starts, from = append(starts, after), after
				used -= before
			} else if from < i {
				starts, from = append(starts, i), i
				used = 0
			}

			after = -1
		}

		used += c.cells

		if blank(c) && i+1 < len(cells) && !blank(cells[i+1]) {
			after, before = i+1, used
		}
	}

	return starts
}

func nextCell(blocks []Block, start int, runes []rune, i int) cell {
	if b, ok := blockAtRune(blocks, start, runes, i); ok {
		return cell{text: b.Label(), cells: b.Width(), runes: b.RuneTo - b.RuneFrom, units: b.To - b.From, block: &b}
	}

	text := string(runes[i])

	return cell{text: text, cells: ansi.StringWidth(text), runes: 1, units: len(utf16.Encode(runes[i : i+1]))}
}

// put adds a cell at unit offset to the row.
func (w *lineWriter) put(c cell, offset int) {
	if c.block != nil {
		w.endPlain()

		w.atoms = append(w.atoms, Atom{Text: c.text, Start: offset, Block: c.block})
	} else {
		if w.plain.Len() == 0 {
			w.plainS = offset
		}

		_, _ = w.plain.WriteString(c.text) // writes to a [strings.Builder] cannot fail
	}

	_, _ = w.row.WriteString(c.text) // writes to a [strings.Builder] cannot fail

	w.width += c.cells
}

// blockAtRune is the block starting at rune i.
func blockAtRune(blocks []Block, start int, runes []rune, i int) (Block, bool) {
	if len(blocks) == 0 {
		return Block{}, false
	}

	at := start + units(runes[:i])

	for _, b := range blocks {
		if b.From == at {
			return b, true
		}
	}

	return Block{}, false
}

// window picks the h rows to show so that the cursor row is among them.
func window(total, cursorRow, h int) (from, to int) {
	if total <= h {
		return 0, total
	}

	from = min(max(cursorRow-(h-1), 0), total-h)

	return from, from + h
}
