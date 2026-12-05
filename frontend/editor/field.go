package editor

import (
	"slices"

	fe "github.com/MichaelKinsy/PiG/extensions/sdk/frontend"

	"github.com/8-six/pig-crush/frontend/keys"
)

// Field is a text with a cursor and a selection, edited by key presses. Offsets are runes. The selection runs between
// Anchor and Cursor; the two are equal when nothing is selected.
type Field struct {
	Text           []rune
	Cursor, Anchor int
	// Multiline lets up and down move between the lines of the text; a single-line field leaves them to the caller.
	Multiline bool
	// Blocks makes a pasted image's path one cell: moves skip it and deletes take all of it.
	Blocks bool
}

// NewField is text with the cursor at its end.
func NewField(text string) Field {
	runes := []rune(text)

	return Field{Text: runes, Cursor: len(runes), Anchor: len(runes)}
}

// FieldAt is text with a cursor and an anchor given in UTF-16 units, as PiG's editor counts them.
func FieldAt(text string, cursor, anchor int) Field {
	runes := []rune(text)

	return Field{Text: runes, Cursor: runeIndex(runes, cursor), Anchor: runeIndex(runes, anchor), Multiline: true}
}

// String is the text.
func (f *Field) String() string { return string(f.Text) }

// HasSelection reports a non-empty selection.
func (f *Field) HasSelection() bool { return f.Cursor != f.Anchor }

// Span is the selected runes [from, to); empty when nothing is selected.
func (f *Field) Span() (from, to int) { return min(f.Cursor, f.Anchor), max(f.Cursor, f.Anchor) }

// Selected is the selected text.
func (f *Field) Selected() string {
	from, to := f.Span()

	return string(f.Text[from:to])
}

// CursorUnits is the cursor in UTF-16 units.
func (f *Field) CursorUnits() int { return units(f.Text[:f.Cursor]) }

// AnchorUnits is the anchor in UTF-16 units.
func (f *Field) AnchorUnits() int { return units(f.Text[:f.Anchor]) }

// DeleteSelection removes the selected text and reports whether there was any.
func (f *Field) DeleteSelection() bool {
	from, to := f.Span()
	if from == to {
		return false
	}

	from, to = f.whole(from, to)

	f.Text = slices.Delete(f.Text, from, to)
	f.Cursor, f.Anchor = from, from

	return true
}

// Insert replaces the selection with text.
func (f *Field) Insert(text string) {
	f.DeleteSelection()

	runes := []rune(text)
	f.Text = slices.Insert(f.Text, f.Cursor, runes...)
	f.Cursor += len(runes)
	f.Anchor = f.Cursor
}

// Press applies an editing or moving key and reports whether the field took it. ctrl+c, ctrl+x, enter, escape, tab and
// the page keys are never taken.
func (f *Field) Press(k keys.Key) bool {
	if k.Release {
		return false
	}

	switch k.Name { //nolint:exhaustive // the other keys are not the field's
	case keys.Text:
		return f.pressText(k)
	case keys.Left, keys.Right, keys.Home, keys.End:
		f.move(k)
	case keys.Up, keys.Down:
		if !f.Multiline {
			return false
		}

		f.move(k)
	case keys.Backspace:
		f.erase(k, -1)
	case keys.Delete:
		f.erase(k, 1)
	default:
		return false
	}

	return true
}

// Edit is the edit that turns the editor's text old into the field's text, with the cursor in place; changed reports
// that the text differs. Len is old's length in UTF-16 units.
func (f *Field) Edit(old string) (edit fe.Edit, changed bool) {
	before, after := []rune(old), f.Text

	prefix := 0
	for prefix < len(before) && prefix < len(after) && before[prefix] == after[prefix] {
		prefix++
	}

	suffix := 0
	for suffix < len(before)-prefix && suffix < len(after)-prefix &&
		before[len(before)-1-suffix] == after[len(after)-1-suffix] {
		suffix++
	}

	edit = fe.Edit{
		From:   units(before[:prefix]),
		To:     units(before[:len(before)-suffix]),
		Text:   string(after[prefix : len(after)-suffix]),
		Cursor: f.CursorUnits(),
		Len:    units(before),
	}

	return edit, string(before) != string(after)
}

// ctrlKeys and altKeys are the emacs-style editing keys, by the character they are typed with.
//
//nolint:gochecknoglobals // fixed key tables
var (
	ctrlKeys = map[string]func(*Field){
		"a": func(f *Field) { f.moveTo(f.lineStart()) },
		"e": func(f *Field) { f.moveTo(f.lineEnd()) },
		"w": func(f *Field) { f.erase(keys.Key{Ctrl: true}, -1) },
		"u": func(f *Field) { f.cut(f.lineStart(), f.Cursor) },
		"k": func(f *Field) { f.cut(f.Cursor, f.lineEnd()) },
	}
	altKeys = map[string]func(*Field){
		"b": func(f *Field) { f.moveTo(WordStart(f.Text, f.Cursor)) },
		"f": func(f *Field) { f.moveTo(WordEnd(f.Text, f.Cursor)) },
		"d": func(f *Field) { f.cut(f.Cursor, WordEnd(f.Text, f.Cursor)) },
	}
)

func (f *Field) pressText(k keys.Key) bool {
	if k.Plain() {
		f.Insert(k.Text)

		return true
	}

	table := ctrlKeys
	if k.Alt && !k.Ctrl {
		table = altKeys
	} else if !k.Ctrl || k.Alt {
		return false
	}

	command, ok := table[k.Text]
	if ok {
		command(f)
	}

	return ok
}

// moveTo puts the cursor at an offset and drops the selection.
func (f *Field) moveTo(at int) {
	f.Cursor = min(max(at, 0), len(f.Text))
	f.Anchor = f.Cursor
}

// extendTo puts the cursor at an offset and keeps the anchor.
func (f *Field) extendTo(at int) { f.Cursor = min(max(at, 0), len(f.Text)) }

// move handles the arrows, home and end with their shift (extend), ctrl and alt (word, document) modifiers. Left or
// right with a selection and no modifier goes to its start or end.
func (f *Field) move(k keys.Key) {
	if from, to := f.Span(); from != to && !k.Shift && !k.Ctrl && !k.Alt {
		switch k.Name { //nolint:exhaustive // only left and right collapse
		case keys.Left:
			f.moveTo(from)

			return
		case keys.Right:
			f.moveTo(to)

			return
		default:
		}
	}

	at := f.target(k)
	if f.Blocks {
		at = snap(Blocks(string(f.Text)), at, at-f.Cursor)
	}

	if k.Shift {
		f.extendTo(at)
	} else {
		f.moveTo(at)
	}
}

// whole widens the runes [from, to) to cover every image block they touch.
func (f *Field) whole(from, to int) (start, end int) {
	if !f.Blocks {
		return from, to
	}

	blocks := Blocks(string(f.Text))

	return snap(blocks, from, -1), snap(blocks, to, 1)
}

// target is the offset a moving key leads to.
func (f *Field) target(k keys.Key) int {
	word := k.Ctrl || k.Alt

	switch k.Name { //nolint:exhaustive // only moving keys reach here
	case keys.Left:
		if word {
			return WordStart(f.Text, f.Cursor)
		}

		return f.Cursor - 1
	case keys.Right:
		if word {
			return WordEnd(f.Text, f.Cursor)
		}

		return f.Cursor + 1
	case keys.Home:
		if k.Ctrl {
			return 0
		}

		return f.lineStart()
	case keys.End:
		if k.Ctrl {
			return len(f.Text)
		}

		return f.lineEnd()
	case keys.Up:
		return f.vertical(-1)
	default:
		return f.vertical(1)
	}
}

// erase deletes the selection, else a word (ctrl or alt) or a rune before (dir -1) or after (dir 1) the cursor.
func (f *Field) erase(k keys.Key, dir int) {
	if f.DeleteSelection() {
		return
	}

	word := k.Ctrl || k.Alt

	switch {
	case dir < 0 && word:
		f.cut(WordStart(f.Text, f.Cursor), f.Cursor)
	case dir < 0:
		f.cut(f.Cursor-1, f.Cursor)
	case word:
		f.cut(f.Cursor, WordEnd(f.Text, f.Cursor))
	default:
		f.cut(f.Cursor, f.Cursor+1)
	}
}

// cut removes the runes [from, to) and puts the cursor at from.
func (f *Field) cut(from, to int) {
	from, to = max(from, 0), min(to, len(f.Text))
	if from >= to {
		return
	}

	from, to = f.whole(from, to)

	f.Text = slices.Delete(f.Text, from, to)
	f.Cursor, f.Anchor = from, from
}

func (f *Field) lineStart() int {
	i := f.Cursor
	for i > 0 && f.Text[i-1] != '\n' {
		i--
	}

	return i
}

func (f *Field) lineEnd() int {
	i := f.Cursor
	for i < len(f.Text) && f.Text[i] != '\n' {
		i++
	}

	return i
}

// vertical is the offset one line up (-1) or down (1) at the same column, or the text's start or end at the first or
// last line.
func (f *Field) vertical(dir int) int {
	start := f.lineStart()
	column := f.Cursor - start

	if dir < 0 {
		if start == 0 {
			return 0
		}

		prevEnd := start - 1
		prevStart := prevEnd

		for prevStart > 0 && f.Text[prevStart-1] != '\n' {
			prevStart--
		}

		return prevStart + min(column, prevEnd-prevStart)
	}

	end := f.lineEnd()
	if end >= len(f.Text) {
		return len(f.Text)
	}

	nextStart := end + 1
	nextEnd := nextStart

	for nextEnd < len(f.Text) && f.Text[nextEnd] != '\n' {
		nextEnd++
	}

	return nextStart + min(column, nextEnd-nextStart)
}

// runeIndex is the rune offset of a UTF-16 offset, rounded down.
func runeIndex(runes []rune, offset int) int {
	at := 0

	for at < len(runes) && units(runes[:at+1]) <= offset {
		at++
	}

	return at
}
