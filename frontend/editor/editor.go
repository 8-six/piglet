// Package editor paints Crush's prompt: glyphs, placeholders, a height that grows with the text, the cursor, attachment
// chips and the help row under it.
package editor

import (
	"cmp"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf16"
	"unicode/utf8"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/hints"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/style"
)

// Action is an editing key that PiG's editor does not take but the frontend carries out with Env.Edit and Env.Undo.
type Action int

// The actions of Decode.
const (
	DeleteWordBack Action = iota + 1
	DeleteWordForward
	DocStart
	DocEnd
	Undo
	Redo
)

// Modifier bits of CSI u and xterm, after the offset of one; lock keys are ignored.
const (
	modShift = 1
	modAlt   = 2
	modCtrl  = 4
	modLocks = 64 | 128

	codeBackspace = "127"
	codeUndo      = "122" // z
	codeUndoUpper = "90"  // Z
)

// Decode reads input as one of the actions: ctrl+backspace, ctrl+delete and alt+delete, ctrl+home and ctrl+end, ctrl+z
// (undo) and ctrl+shift+z (redo).
func Decode(input string) (Action, bool) {
	body, ok := strings.CutPrefix(input, "\x1b[")
	if !ok || body == "" {
		return 0, false
	}

	final := body[len(body)-1]
	params := body[:len(body)-1]

	if final == '~' {
		if rest, ok := strings.CutPrefix(params, "27;"); ok { // modifyOtherKeys: 27;mods;code
			mods, code, _ := strings.Cut(rest, ";")

			return decodeKey(code, mods, "u")
		}
	}

	spec, mods, _ := strings.Cut(params, ";")
	code, _, _ := strings.Cut(spec, ":")

	return decodeKey(code, mods, string(final))
}

// keyActions lists each key: its final byte, code and modifiers.
var keyActions = []struct { //nolint:gochecknoglobals // fixed table
	final, code string
	mods        int
	action      Action
}{
	{"u", codeBackspace, modCtrl, DeleteWordBack},
	{"~", "3", modCtrl, DeleteWordForward},
	{"~", "3", modAlt, DeleteWordForward},
	{"H", "1", modCtrl, DocStart},
	{"~", "1", modCtrl, DocStart},
	{"F", "1", modCtrl, DocEnd},
	{"~", "4", modCtrl, DocEnd},
	{"u", codeUndo, modCtrl, Undo},
	{"u", codeUndo, modCtrl | modShift, Redo},
	{"u", codeUndoUpper, modCtrl | modShift, Redo},
}

// decodeKey maps a key code and modifiers ("mods[:event]") to an action; final is u, ~, H or F.
func decodeKey(code, modField, final string) (Action, bool) {
	modText, event, _ := strings.Cut(modField, ":")
	if event != "" && event != "1" && event != "2" {
		return 0, false
	}

	number, err := strconv.Atoi(modText)
	if err != nil || number < 1 {
		return 0, false
	}

	mods := (number - 1) &^ modLocks

	for _, key := range keyActions {
		if key.final == final && key.code == code && key.mods == mods {
			return key.action, true
		}
	}

	return 0, false
}

// ActionEdit is the edit an action makes to text with the cursor at cursor (UTF-16 units); ok is false when it changes
// nothing or is not an edit (Undo, Redo).
func ActionEdit(action Action, text string, cursor int) (edit fe.Edit, ok bool) {
	runes := []rune(text)
	length := units(runes)
	cursor = min(max(cursor, 0), length)

	at := 0 // the cursor as a rune offset

	for at < len(runes) && units(runes[:at+1]) <= cursor {
		at++
	}

	edit = fe.Edit{Len: length}

	switch action { //nolint:exhaustive // Undo and Redo are not edits
	case DeleteWordBack:
		from := units(runes[:WordStart(runes, at)])
		edit.From, edit.To, edit.Cursor = from, cursor, from
	case DeleteWordForward:
		edit.From, edit.To, edit.Cursor = cursor, units(runes[:WordEnd(runes, at)]), cursor
	case DocStart:
		edit.From, edit.To, edit.Cursor = cursor, cursor, 0
	case DocEnd:
		edit.From, edit.To, edit.Cursor = cursor, cursor, length
	default:
		return fe.Edit{}, false
	}

	return edit, edit.From != edit.To || edit.Cursor != cursor
}

// ReplaceAll is the edit that makes next the editor's whole text, the cursor at its end.
func ReplaceAll(current, next string) fe.Edit {
	length := len(utf16.Encode([]rune(current)))

	return fe.Edit{From: 0, To: length, Text: next, Cursor: len(utf16.Encode([]rune(next))), Len: length}
}

const (
	maxChipName = 15
	chipGap     = 1
)

// textIcon is Crush's icon for a text attachment.
const textIcon = style.TextIcon

var pasteMarker = regexp.MustCompile(`\[paste #(\d+)(?: (\+\d+ lines|\d+ chars))?\]`)

// Chips lists the attachments PiG shows in the editor text as paste markers, one label per marker.
func Chips(text string) []string {
	matches := pasteMarker.FindAllStringSubmatch(text, -1)
	labels := make([]string, 0, len(matches))

	for _, m := range matches {
		labels = append(labels, "paste #"+m[1])
	}

	return labels
}

// FitChips drops chips from the end until the row fits width, leaving room for an "N more…" hint.
func FitChips(labels []string, width int) (shown []string, more int) {
	used := 0

	for i, label := range labels {
		label = ansi.Truncate(label, maxChipName, style.Ellipsis)
		need := chipWidth(label) + chipGap

		if used+need > width || (i < len(labels)-1 && used+need+moreWidth(len(labels)-i-1) > width) {
			return shown, len(labels) - i
		}

		shown = append(shown, label)
		used += need
	}

	return shown, 0
}

func chipWidth(label string) int {
	return ansi.StringWidth(" " + textIcon + " " + label + " ")
}

func moreWidth(n int) int {
	return ansi.StringWidth(strconv.Itoa(n) + " more" + style.Ellipsis)
}

// ChipRow paints the chips above the text, or "" without chips.
func ChipRow(palette style.Palette, labels []string, width int) string {
	shown, more := FitChips(labels, width)
	row := &strings.Builder{}

	for _, label := range shown {
		chip := " " + textIcon + " " + label + " "
		// Writes to a [strings.Builder] cannot fail.
		_, _ = row.WriteString(palette.Bg(style.Chip, palette.Fg(style.OnPrimary, chip)) + " ")
	}

	if more > 0 {
		_, _ = row.WriteString(palette.Fg(style.FgSubtle, strconv.Itoa(more)+" more"+style.Ellipsis))
	}

	return row.String()
}

// TextRow is how many rows above the first text row the editor draws: one for the attachment chip row.
func TextRow(text string) int {
	n := 0
	if style.Pi && Rules {
		n = 1 // the Pi look's rule above the text
	}

	if len(Chips(text)) > 0 {
		return n + 1
	}

	return n
}

// Field is a text with a cursor and a selection, edited by key presses.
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

// Press applies an editing or moving key and reports whether the field took it.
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
		From: units(before[:prefix]), To: units(before[:len(before)-suffix]),
		Text: string(after[prefix : len(after)-suffix]), Cursor: f.CursorUnits(), Len: units(before),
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

// move handles the arrows, home and end with their shift (extend), ctrl and alt (word, document) modifiers.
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

// State is what the agent is doing and whether the composer holds text, which changes the placeholder and the hints.
type State int

// The states of the editor: Drafting adds text to the idle or working state, where ctrl+d does not quit.
const (
	Ready State = iota
	Working
	Drafting
	WorkingDrafting
)

// hasText reports whether the composer holds text.
func (s State) hasText() bool { return s == Drafting || s == WorkingDrafting }

// working reports whether the agent is working.
func (s State) working() bool { return s == Working || s == WorkingDrafting }

// Hint is one key and what it does. Rank orders what is kept when the row is narrow: lower ranks stay longest.
type Hint struct {
	Key, Desc string
	Rank      int
}

// Hints are the keys the help row lists, in the order it shows them; a narrow row keeps them by Rank.
func Hints(state State) []Hint {
	row := []Hint{
		{"enter", "send", 0}, {"ctrl+j", "newline", 3}, {"ctrl+p", "commands", 2}, {"?", "keys", 1},
	}
	if state.hasText() {
		row = append(row, Hint{"ctrl+c", "clear", 4})
	}

	if state == Ready {
		row = append(row, Hint{"ctrl+d", "quit", 5})
	}

	if state.working() {
		row = append([]Hint{{"esc", "cancel", 0}}, row...)
	}

	return row
}

// fitHints marks which hints fit in room cells next to the parts already shown, keeping lower ranks first and
// dropping every lower-ranked hint once one does not fit.
func fitHints(list []Hint, room int, shown int, sepWidth int) []bool {
	order := make([]int, len(list))
	for i := range order {
		order[i] = i
	}

	slices.SortStableFunc(order, func(a, b int) int { return cmp.Compare(list[a].Rank, list[b].Rank) })

	keep := make([]bool, len(list))
	used := 0

	for _, i := range order {
		need := ansi.StringWidth(list[i].Key + " " + list[i].Desc)
		if shown > 0 || used > 0 {
			need += sepWidth
		}

		if used+need > room {
			break
		}

		keep[i] = true
		used += need
	}

	return keep
}

// Item is a status split into a bold key and a dim value.
type Item struct{ Key, Value string }

// StatusItems turns extension statuses into items: a middle dot and a bullet split a status, and the first word of each
// part is its key.
func StatusItems(statuses []string) []Item {
	var items []Item

	for _, status := range statuses {
		clean := strings.Map(func(r rune) rune {
			if unicode.Is(unicode.So, r) || unicode.Is(unicode.Sk, r) {
				return '\x01'
			}

			return r
		}, ansi.Strip(status))

		for _, part := range strings.FieldsFunc(clean, func(r rune) bool {
			return string(r) == style.DetailSeparator || string(r) == style.Bullet
		}) {
			part = strings.Join(strings.Fields(strings.TrimLeft(part, "\x01 ")), " ")
			part = strings.Join(strings.Fields(strings.ReplaceAll(part, "\x01", " "+style.DetailSeparator+" ")), " ")

			key, value, _ := strings.Cut(part, " ")
			if key != "" {
				items = append(items, Item{Key: key, Value: value})
			}
		}
	}

	return items
}

// HelpRow paints the row under the editor: fact status items as Chips joined by ` · `, then key hints from help.Model
// joined by ` • `; only the hints that fit are shown.
func HelpRow(palette style.Palette, width int, statuses []string, state State) string {
	bullet := " " + palette.Fg(style.TextSubtle, style.Bullet) + " "
	dot := hints.Separator(palette)
	dotWidth := ansi.StringWidth(" " + style.DetailSeparator + " ")
	bulletWidth := ansi.StringWidth(" " + style.Bullet + " ")

	var statusParts []string

	used := 0

	const (
		chipPad   = " "
		chipSides = 2
	)

	for _, item := range StatusItems(statuses) {
		plain := strings.TrimSpace(item.Key + " " + item.Value)
		need := ansi.StringWidth(plain) + chipSides*ansi.StringWidth(chipPad)

		if len(statusParts) > 0 {
			need += dotWidth
		}

		if used+need > width {
			break
		}

		painted := palette.Fill(style.Chip, style.OnPrimary, chipPad+plain+chipPad)

		statusParts = append(statusParts, painted)
		used += need
	}

	statusText := strings.Join(statusParts, dot)
	if len(statusParts) > 0 {
		used += bulletWidth
	}

	all := Hints(state)
	keep := fitHints(all, width-used, len(statusParts), bulletWidth)
	list := make([]hints.Item, 0, len(all))

	for i, hint := range all {
		if keep[i] {
			list = append(list, hints.Item{Key: hint.Key, Desc: hint.Desc})
		}
	}

	hintText := hints.Render(palette, list)
	if statusText == "" {
		return hintText
	}

	if hintText == "" {
		return statusText
	}

	return statusText + bullet + hintText
}

// imageIcon is the glyph of an image block, next to the text attachment's icon.
const imageIcon = style.ImageIcon

// imagePath is the file PiG writes for an image pasted from the clipboard and inserts into the text as its path.
var imagePath = regexp.MustCompile(`(?:/(?:[^\s/]+/)*)?pi-clipboard-[0-9a-fA-F-]{36}\.(?:png|jpe?g|gif|webp)`)

// Block is a pasted image's path in the editor text.
type Block struct {
	// From and To are the path's UTF-16 range in the text.
	From, To int
	// RuneFrom and RuneTo are the same range in runes.
	RuneFrom, RuneTo int
	// N counts the blocks of the text from 1.
	N int
	// Path is the file path.
	Path string
}

// Label is the text shown for the block, padded as an attachment chip is.
func (b Block) Label() string { return " " + imageIcon + " image #" + strconv.Itoa(b.N) + " " }

// Width is the cells of Label.
func (b Block) Width() int { return ansi.StringWidth(b.Label()) }

// Token is the label as one word, with no breaking space, for text that passes through a wrapping renderer.
func (b Block) Token() string { return imageIcon + " image #" + strconv.Itoa(b.N) }

// Blocks finds the image paths in text, in order.
func Blocks(text string) []Block {
	found := imagePath.FindAllStringIndex(text, -1)
	blocks := make([]Block, 0, len(found))

	for i, m := range found {
		before := text[:m[0]]
		path := text[m[0]:m[1]]
		from := utf8.RuneCountInString(before)

		blocks = append(blocks, Block{
			From: len(utf16Units(before)), To: len(utf16Units(before + path)),
			RuneFrom: from, RuneTo: from + utf8.RuneCountInString(path), N: i + 1, Path: path,
		})
	}

	return blocks
}

// snap moves a rune offset that falls inside a block to the block's start (dir < 0) or end (dir >= 0).
func snap(blocks []Block, at, dir int) int {
	for _, b := range blocks {
		if at > b.RuneFrom && at < b.RuneTo {
			if dir < 0 {
				return b.RuneFrom
			}

			return b.RuneTo
		}
	}

	return at
}

// BlockAtCell is the image block drawn at a cell of the editor's text rows: row counts from the first text row, col
// from the first cell after the prompt. Rows that scroll out of view are accounted for.
func BlockAtCell(text string, cursor, width, row, col int) (Block, bool) {
	lay := WrapBlocks(text, cursor, width-PromptWidth)
	top, _ := window(len(lay.Rows), lay.CursorRow, MaxTextRows)

	row += top
	if row < 0 || row >= len(lay.Atoms) {
		return Block{}, false
	}

	at := 0

	for _, a := range lay.Atoms[row] {
		cells := ansi.StringWidth(a.Text)
		if a.Block != nil && col >= at && col < at+cells {
			return *a.Block, true
		}

		at += cells
	}

	return Block{}, false
}

// ReplaceBlocks swaps each image path of text for the string label returns, numbering the blocks from 1.
func ReplaceBlocks(text string, label func(Block) string) string {
	n := 0

	return imagePath.ReplaceAllStringFunc(text, func(path string) string {
		n++

		return label(Block{N: n, Path: path})
	})
}

// IsNewline reports whether input is ctrl+j or shift+enter: a raw line feed, CSI u (with optional event type and
// alternate-key fields, as kitty sends them) or xterm modifyOtherKeys.
func IsNewline(input string) bool {
	if input == "\n" {
		return true
	}

	if body, ok := strings.CutSuffix(strings.TrimPrefix(input, "\x1b["), "u"); ok && body != input {
		return csiUNewline(body)
	}

	if body, ok := strings.CutSuffix(strings.TrimPrefix(input, "\x1b[27;"), "~"); ok && body != input {
		return body == "2;13"
	}

	return false
}

// csiUNewline decodes "code[:alt...][;mods[:event]]" and accepts shift+enter and ctrl+j presses and repeats.
func csiUNewline(body string) bool {
	spec, mods, _ := strings.Cut(body, ";")
	key, _, _ := strings.Cut(spec, ":")
	mod, event, _ := strings.Cut(mods, ":")

	if event != "" && event != "1" && event != "2" {
		return false
	}

	switch key + ";" + mod {
	case "13;2", "106;5":
		return true
	default:
		return false
	}
}

// NewlineEdit inserts a line break at the cursor; cursor is a UTF-16 offset into text.
func NewlineEdit(text string, cursor int) fe.Edit {
	length := len(utf16.Encode([]rune(text)))
	cursor = min(max(cursor, 0), length)

	return fe.Edit{From: cursor, To: cursor, Text: "\n", Cursor: cursor + 1, Len: length}
}

// units counts the UTF-16 code units of runes.
func units(runes []rune) int { return len(utf16.Encode(runes)) }

// units16 is the UTF-16 code units of runes.
func units16(runes []rune) []uint16 { return utf16.Encode(runes) }

// utf16Units is the UTF-16 code units of s.
func utf16Units(s string) []uint16 { return units16([]rune(s)) }

//nolint:gochecknoglobals // Crush's fixed placeholder texts
var (
	readyPlaceholders   = []string{"Ready!", "Ready...", "Ready?", "Ready for instructions"}
	workingPlaceholders = []string{"Working!", "Working...", "Processing...", "Thinking..."}
)

// Placeholder is the hint shown while the editor is empty; pick selects one of Crush's texts and stays fixed per run.
func Placeholder(state State, pick int) string {
	texts := readyPlaceholders
	if state == Working {
		texts = workingPlaceholders
	}

	return texts[pick%len(texts)]
}

// startingPlaceholder replaces the ready placeholder while PiG's input loop is not yet taking input.
const startingPlaceholder = "Starting..."

// Options are the parts of the editor's look that the session decides.
type Options struct {
	// From and To are the selected UTF-16 range; empty for no selection.
	From, To int
	// Blocks draws a pasted image's path as one block.
	Blocks bool
	// Hover is the UTF-16 start of the hovered image block, or -1.
	Hover int
	// Starting shows the starting placeholder while PiG's input loop is not yet taking input.
	Starting bool
}

// ViewWith is View with a selection, image blocks and a hovered block.
func ViewWith(palette style.Palette, ed fe.Editor, width, pick int, state State, opt Options) []string {
	var lines []string

	chips := Chips(ed.Text)
	if len(chips) > 0 {
		lines = append(lines, ChipRow(palette, chips, width))
	}

	first := len(lines)

	if ed.Text == "" {
		placeholder := Placeholder(state, pick)
		if ed.Placeholder != "" {
			placeholder = ed.Placeholder
		}

		if opt.Starting {
			placeholder = startingPlaceholder
		}

		lines = append(lines, emptyRow(palette, placeholder))
	} else {
		lines = append(lines, textRows(palette, ed, width, opt)...)
	}

	for len(lines) < first+MinTextRows {
		lines = append(lines, promptAt(palette, len(lines)-first))
	}

	if style.Pi && Rules {
		rule := palette.Rule(style.Separator, width)

		return append(append([]string{rule}, lines...), rule)
	}

	if style.Pi {
		return lines
	}

	return append(lines, "")
}

func promptFirst(palette style.Palette) string {
	if style.Pi || Bare {
		return ""
	}

	return palette.Bold(style.Success, " "+style.PromptFirst)
}

func promptAt(palette style.Palette, row int) string {
	if style.Pi || Bare {
		return ""
	}

	if row == 0 {
		return promptFirst(palette)
	}

	return palette.Fg(style.TextSubtle, style.PromptMore)
}

// withCursor draws a block cursor on the cell at col of s, or after it.
func withCursor(s string, col int) string {
	head := ansi.Truncate(s, col, "")
	rest := ansi.Cut(s, col, ansi.StringWidth(s)+1)

	if rest == "" {
		return head + style.Reverse(" ")
	}

	cell := ansi.Truncate(rest, 1, "")

	return head + style.Reverse(cell) + ansi.Cut(rest, 1, ansi.StringWidth(rest)+1)
}

// paintRow draws the atoms of a row: image blocks as chips, the rest with the selection.
func paintRow(palette style.Palette, atoms []Atom, opt Options) string {
	var out strings.Builder

	for _, a := range atoms {
		if a.Block == nil {
			_, _ = out.WriteString(paintSpan(palette, a.Text, a.Start, opt.From, opt.To))

			continue
		}

		_, _ = out.WriteString(paintBlock(palette, a, opt)) // writes to a [strings.Builder] cannot fail
	}

	return out.String()
}

// paintBlock draws an image block like an attachment chip; hovered and selected blocks shift colour.
func paintBlock(palette style.Palette, a Atom, opt Options) string {
	switch {
	case opt.From < opt.To && a.Start >= opt.From && a.Block.To <= opt.To:
		return palette.Fill(style.Accent, style.OnPrimary, a.Text)
	case opt.Hover == a.Start:
		return palette.Bg(style.Chip, palette.Fg(style.OnPrimary, a.Text))
	default:
		return palette.Bg(style.Chip, palette.Fg(style.OnPrimary, a.Text))
	}
}

// paintSpan draws the runes of row, which starts at UTF-16 offset start, that lie in [from, to) as selected.
func paintSpan(palette style.Palette, row string, start, from, to int) string {
	var out, run strings.Builder

	flush := func() {
		if run.Len() > 0 {
			_, _ = out.WriteString(palette.Fill(style.SelBg, style.SelFg, run.String()))
			run.Reset()
		}
	}

	at := start

	for _, r := range row {
		width := len(utf16.Encode([]rune{r}))

		if at >= from && at < to {
			_, _ = run.WriteRune(r) // writes to a [strings.Builder] cannot fail
		} else {
			flush()

			_, _ = out.WriteRune(r) // writes to a [strings.Builder] cannot fail
		}

		at += width
	}

	flush()

	return out.String()
}

// emptyRow is the first row of an empty editor: the prompt, the cursor and the placeholder.
func emptyRow(palette style.Palette, placeholder string) string {
	return promptFirst(palette) + withCursor(palette.Fg(style.FgMoreSubtle, placeholder), 0)
}

// textRows are the rows of the text that show: the window around the cursor, each with its prompt.
func textRows(palette style.Palette, ed fe.Editor, width int, opt Options) []string {
	lay := Wrap(ed.Text, ed.Cursor, width-PromptWidth)
	if opt.Blocks {
		lay = WrapBlocks(ed.Text, ed.Cursor, width-PromptWidth)
	}

	top, bottom := window(len(lay.Rows), lay.CursorRow, MaxTextRows)
	rows := make([]string, 0, bottom-top)

	for i := top; i < bottom; i++ {
		text := paintRow(palette, lay.Atoms[i], opt)

		if opt.From >= opt.To && i == lay.CursorRow {
			text = withCursor(text, lay.CursorCol)
		}

		rows = append(rows, promptAt(palette, i)+text)
	}

	return rows
}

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

// WordStart is the offset (in runes) where the word before offset begins: spaces are skipped, then the run of letters
// and digits or of punctuation.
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

// PromptWidth is the cells of the prompt glyph; the text starts after it. The Pi look has no glyph.
var PromptWidth = piOr(0, 4) //nolint:gochecknoglobals,mnd // prototype switch

// MinTextRows bounds the text area's height from below; the Pi look starts at one row and grows.
var MinTextRows = piOr(1, 3) //nolint:gochecknoglobals,mnd // prototype switch

// Bare drops the prompt glyphs: a layout that boxes the editor shows the text alone, as Pi does.
var Bare = false //nolint:gochecknoglobals // prototype switch

// Rules draws the Pi look's rules above and below the text; a layout that frames the editor itself turns them off.
var Rules = true //nolint:gochecknoglobals // prototype switch

// MaxTextRows is the tallest the text area grows before it scrolls.
const MaxTextRows = 15

func piOr(pi, crush int) int {
	if style.Pi {
		return pi
	}

	return crush
}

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

	for i := 0; i < len(runes); {
		c := nextCell(blocks, start, runes, i)

		if w.width+c.cells > width && w.width > 0 {
			flush()
		}

		if offset == cursor || (c.block != nil && cursor > offset && cursor < offset+c.units) {
			l.CursorRow, l.CursorCol = len(l.Rows), w.width
		}

		w.put(c, offset)

		offset += c.units
		i += c.runes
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

// blockAtRune is the block that starts at rune i of a line that starts at unit offset start; blocks hold offsets of the
// whole text.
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
