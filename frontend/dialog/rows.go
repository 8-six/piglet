package dialog

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

// Row is one list entry.
type Row struct {
	Title, Info string
	// Tag is dim text after the title, such as the owner of a setting. Note is a marker kept before Info, on the right:
	// a check for the current choice or a word such as "default". Info is always the last column, so on every row it ends
	// at the same cell.
	Tag, Note string
	// Match are the rune indexes of Title the filter matched.
	Match []int
	// Swatch is a run of coloured blocks (style.Swatch) of SwatchCells cells, drawn after Info; the author-like Info is
	// cut first when the column is narrow, and the swatch is dropped when it cannot fit at all.
	Swatch string
	// Hover marks the row under the pointer.
	Hover bool
	// Edit, when set, replaces Info with a text input and paints the row in the primary colour.
	Edit *Input
}

// split fits a row into width cells: one cell of padding on each side, the info column capped at half the line, the
// title cut to what is left. gap is the blank run between them.
func split(title, info string, width int) (cutTitle, cutInfo string, gap int) {
	line := max(0, width-padCells)

	infoWidth := 0

	if info != "" {
		if limit := line / halves; ansi.StringWidth(info)+2 > limit {
			info = ansi.Truncate(info, max(0, limit-padCells), style.Ellipsis)
		}

		cutInfo = " " + info + " "
		infoWidth = ansi.StringWidth(cutInfo)
	}

	cutTitle = ansi.Truncate(title, max(0, line-infoWidth), style.Ellipsis)

	return cutTitle, cutInfo, max(0, line-ansi.StringWidth(cutTitle)-infoWidth)
}

// rowState is how a row is drawn.
type rowState int

const (
	blurred rowState = iota
	focused
)

// paint draws a row exactly width cells wide; the selected one is primary with onPrimary text.
func (r Row) paint(palette style.Palette, width int, state rowState) string {
	if r.Edit != nil {
		return r.paintEdit(palette, width)
	}

	title, info := underline(r.Title, r.Match), r.Info
	info = r.withSwatch(info, width)
	tag, note := r.Tag, r.Note

	if state != focused {
		title, info = r.base(palette, title), r.subtle(palette, info)
		tag, note = palette.Fg(style.FgMostSubtle, tag), r.subtle(palette, note)
	}

	if tag != "" {
		title += " " + tag
	}

	info = joinNote(note, info)

	title, info, gap := split(title, info, width)

	if state == focused {
		return palette.Fill(style.Primary, style.OnPrimary, " "+title+strings.Repeat(" ", gap)+info+" ")
	}

	return " " + title + strings.Repeat(" ", gap) + info + " "
}

// joinNote puts the marker before the info: a check and a space, a word and a dot.
func joinNote(note, info string) string {
	switch {
	case note == "" || info == "":
		return note + info
	case ansi.Strip(note) == style.Check:
		return note + " " + info
	default:
		return note + " · " + info
	}
}

// SwatchCells is the width of a swatch: one block for each of base08 to base0F.
const SwatchCells = 8

// withSwatch appends the swatch to info, cutting info (never the swatch) to what the info column can hold.
func (r Row) withSwatch(info string, width int) string {
	if r.Swatch == "" {
		return info
	}

	room := max(0, width-padCells)/halves - padCells - SwatchCells
	if room < 0 {
		return info
	}

	if info == "" {
		return r.Swatch
	}

	if room <= 1 {
		return r.Swatch
	}

	return ansi.Truncate(info, room-1, style.Ellipsis) + " " + r.Swatch
}

// paintEdit draws a row whose value is being typed: the title in primary, the input in the right half.
func (r Row) paintEdit(palette style.Palette, width int) string {
	line := max(0, width-padCells)
	field := r.Edit.view(palette, max(1, line/halves))
	title := ansi.Truncate(r.Title, max(0, line-ansi.StringWidth(field)-1), style.Ellipsis)
	gap := max(1, line-ansi.StringWidth(title)-ansi.StringWidth(field))

	return " " + palette.Fg(style.Primary, title) + strings.Repeat(" ", gap) + field + " "
}

func (r Row) base(palette style.Palette, s string) string {
	if r.Hover {
		return palette.FgHover(style.FgBase, s)
	}

	return palette.Fg(style.FgBase, s)
}

func (r Row) subtle(palette style.Palette, s string) string {
	if r.Hover {
		return palette.FgHover(style.FgMostSubtle, s)
	}

	return palette.Fg(style.FgMostSubtle, s)
}

// underline marks the runes at the given indexes; indexes cut off by truncation are ignored.
func underline(text string, indexes []int) string {
	if len(indexes) == 0 {
		return text
	}

	var out strings.Builder

	for i, r := range []rune(text) {
		if slices.Contains(indexes, i) {
			_, _ = out.WriteString("\x1b[4m" + string(r) + "\x1b[24m")

			continue
		}

		_, _ = out.WriteRune(r)
	}

	return out.String()
}

// Matches returns the rune indexes of text that spell query as a case-insensitive subsequence, or nil when it does not.
func Matches(text, query string) []int {
	if query == "" {
		return nil
	}

	want := []rune(strings.ToLower(query))

	var found []int

	for i, r := range []rune(strings.ToLower(text)) {
		if len(found) < len(want) && r == want[len(found)] {
			found = append(found, i)
		}
	}

	if len(found) < len(want) {
		return nil
	}

	return found
}

// Scroll keeps the selected row inside a window of rows; the zero value starts at the top.
type Scroll struct{ Offset int }

// Follow moves the window the least that shows selected, and returns its offset. selected -1 keeps the window.
func (s *Scroll) Follow(total, selected, height int) int {
	s.Offset = min(max(0, s.Offset), max(0, total-height))

	if selected >= 0 && selected < s.Offset {
		s.Offset = selected
	} else if selected >= s.Offset+height {
		s.Offset = selected - height + 1
	}

	return s.Offset
}

// List paints the rows in a window of height rows at offset, with a scrollbar column when they overflow. Each row is
// width cells wide.
func List(palette style.Palette, rows []Row, selected, offset, height, width int) []string {
	bar := style.Scrollbar{Total: len(rows), View: height, Offset: offset}.Cells(palette, false)
	rowWidth := width

	if bar != nil {
		rowWidth--
	}

	end := min(len(rows), offset+height)
	out := make([]string, 0, height)

	for i := offset; i < end; i++ {
		state := blurred
		if i == selected {
			state = focused
		}

		line := rows[i].paint(palette, rowWidth, state)
		if bar != nil {
			line += bar[i-offset]
		}

		out = append(out, line)
	}

	return out
}
