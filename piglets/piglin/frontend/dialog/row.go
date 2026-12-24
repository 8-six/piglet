package dialog

import (
	"slices"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// Row is one list entry.
type Row struct {
	Title, Info string
	Modified    bool
	// Current marks the item in use with a dot before its title. On a header, one of its hidden rows is in use.
	Current bool
	// Header marks a section label, noninteractive unless it folds.
	Header bool
	Fold   Fold
	// InfoTag is a dim marker inserted after the first word of Info when it fits, or after a one-word Info.
	InfoTag string
	// Tag is dim text after the title, such as the owner of a setting.
	Tag, Note string
	// Match are the rune indexes of Title the filter matched.
	Match []int
	// Pin reserves a star column.
	Pin Pin
	// Hover marks the row under the pointer.
	Hover bool
	// Slide scrolls overflow inside the text columns when positive, in animation steps starting at one.
	Slide int
	// Edit, when set, replaces Info with a text input.
	Edit *Input

	// dotColumn aligns rows when another row is current.
	dotColumn bool
}

// Fold is whether the rows of a header show.
type Fold int

// The states of a header.
const (
	FoldNone Fold = iota // the section cannot close
	FoldOpen
	FoldClosed
)

// Pin is the pinned state of a row that can be pinned.
type Pin int

// The pinned states of a row.
const (
	PinNone Pin = iota
	PinOff
	PinOn
)

// PinCells is the width of the star column of a pinnable row: the star and a space.
const PinCells = 2

// star is the pin marker of a row, which one that could be pinned shows while it is the one looked at.
func (r Row) star(palette style.Palette, state rowState) string {
	switch {
	case r.Pin == PinNone:
		return ""
	case r.Pin == PinOn:
		return palette.Fg(style.AccentText, icon.Pinned.String()) + " "
	case state != blurred || r.Hover:
		return palette.Fg(style.TextSubtle, icon.Unpinned.String()) + " "
	default:
		return strings.Repeat(" ", PinCells)
	}
}

// split fits title and info into room cells, and returns the gap between them.
func split(title, info string, room, slide int) (cutTitle, cutInfo string, gap int) {
	const apart = 2 // the least cells between the two

	if info == "" {
		cutTitle = slideText(title, room, slide)

		return cutTitle, "", max(0, room-ansi.StringWidth(cutTitle))
	}

	limit := max(0, room/halves-apart)
	if title != "" { // a short title leaves its cells to info
		limit = max(limit, room-ansi.StringWidth(title)-apart)
	}

	if ansi.StringWidth(info) > limit {
		info = slideText(info, limit, slide)
	}

	cutTitle = slideText(title, max(0, room-ansi.StringWidth(info)-apart), slide)

	return cutTitle, info, max(0, room-ansi.StringWidth(cutTitle)-ansi.StringWidth(info))
}

// slideText moves the window to the end and back, pausing at both ends.
func slideText(text string, width, step int) string {
	overflow := ansi.StringWidth(text) - width
	if step <= 0 || width <= 0 || overflow <= 0 {
		return ansi.Truncate(text, width, style.Ellipsis)
	}

	const pause = 8

	leg := overflow + pause
	round := leg + leg
	pos := (step - 1) % round
	offset := min(pos, round-pos)
	offset = min(max(0, offset-pause/2), overflow)

	return PadTo(ansi.Cut(text, offset, offset+width), width)
}

// rowState is how a row is drawn.
type rowState int

const (
	blurred rowState = iota
	focused
	resting // the cursor of a list whose keys are elsewhere
)

// RowGutter is the cells before a row's title: the focus bar and a blank.
const RowGutter = 2

// paint draws a row exactly width cells wide.
func (r Row) paint(palette style.Palette, width int, state rowState) string {
	if r.Header && r.Title == "" { // a blank row between sections
		return strings.Repeat(" ", width)
	}

	if r.Header {
		return r.framed(palette, r.headerText(palette, max(0, width-RowGutter-Side)), width, state)
	}

	if r.Edit != nil {
		return r.paintEdit(palette, width)
	}

	lead := r.dot(palette) + r.star(palette, state)
	room := max(0, width-RowGutter-Side-ansi.StringWidth(lead))
	info := joinNote(r.Note, r.taggedInfo(palette, room))
	title := r.title(palette, state == focused)

	if r.Tag != "" {
		title += " " + palette.Fg(style.TextSubtle, r.Tag)
	}

	if r.Modified {
		const mark = " *"

		_, cutInfo, _ := split("", info, room, 0)
		left := max(0, room-ansi.StringWidth(cutInfo)-ansi.StringWidth(mark))
		title = ansi.Truncate(title, left, style.Ellipsis) + palette.Fg(style.TextMuted, mark)
	}

	title, info, gap := split(title, info, room, r.Slide)

	infoToken := style.TextMuted
	if state == focused { // muted text does not read well enough on the selection
		infoToken = style.Text
	}

	return r.framed(palette, lead+title+strings.Repeat(" ", gap)+palette.Fg(infoToken, info), width, state)
}

// framed puts a row's text after the gutter, on the band of the state. No state changes a size.
func (r Row) framed(palette style.Palette, text string, width int, state rowState) string {
	switch {
	case state == focused:
		return palette.FocusRow(" "+text, width)
	case state == resting, r.Hover:
		return palette.HoverRow(PadTo("  "+text, width), width)
	default:
		return PadTo("  "+text, width)
	}
}

// dot marks the row in use, in a column all rows of its list have.
func (r Row) dot(palette style.Palette) string {
	switch {
	case r.Current:
		return palette.Fg(style.AccentText, icon.Current.String()) + " "
	case r.dotColumn:
		return "  "
	default:
		return ""
	}
}

// title paints the title, with the runes that the filter matched set off.
func (r Row) title(palette style.Palette, bold bool) string { //nolint:revive // the weight of the focused row
	paint := func(text string) string {
		if bold {
			return palette.Bold(style.Text, text)
		}

		return palette.Fg(style.Text, text)
	}

	if len(r.Match) == 0 {
		return paint(r.Title)
	}

	var out, run strings.Builder

	for i, char := range []rune(r.Title) {
		if !slices.Contains(r.Match, i) {
			_, _ = run.WriteRune(char) // writes to a [strings.Builder] cannot fail

			continue
		}

		// Writes to a [strings.Builder] cannot fail.
		_, _ = out.WriteString(paint(run.String()) + style.Underline(palette.Bold(style.Warning, string(char))))
		run.Reset()
	}

	return out.String() + paint(run.String())
}

// taggedInfo inserts the marker only when the entire detail still fits.
func (r Row) taggedInfo(palette style.Palette, room int) string {
	if r.InfoTag == "" || ansi.StringWidth(joinNote(r.Note, r.Info)+r.InfoTag)+1 > room/halves-RowGutter {
		return r.Info
	}

	first, rest, _ := strings.Cut(r.Info, " ")

	return strings.TrimSpace(strings.TrimSpace(first+" "+palette.Fg(style.TextSubtle, r.InfoTag)) + " " + rest)
}

// joinNote puts the note before the info, a dot between them.
func joinNote(note, info string) string {
	switch {
	case note == "" || info == "":
		return note + info
	default:
		return note + " " + style.DetailSeparator + " " + info
	}
}

// paintEdit draws a row whose value is being typed: the focus bar, the title and the input in the right half.
func (r Row) paintEdit(palette style.Palette, width int) string {
	room := max(0, width-RowGutter-Side)
	cells := max(1, room/halves)
	field := palette.Panel(style.Surface, r.Edit.view(palette, cells), cells)
	title := ansi.Truncate(r.Title, max(0, room-cells-1), style.Ellipsis)
	gap := max(1, room-ansi.StringWidth(title)-cells)

	return palette.Fg(style.Accent, icon.Cursor.String()) + " " + palette.Bold(style.AccentText, title) +
		strings.Repeat(" ", gap) + field + side
}

// headerText is a section label: its fold marker, its title and its info.
func (r Row) headerText(palette style.Palette, room int) string {
	lead := ""

	switch r.Fold { //nolint:exhaustive // a section that cannot close has no marker
	case FoldOpen:
		lead = palette.Fg(style.TextSubtle, icon.Open.String()) + " "
	case FoldClosed:
		lead = palette.Fg(style.TextSubtle, icon.Closed.String()) + " "
	default:
	}

	info := palette.Fg(style.TextMuted, joinNote(r.Note, r.Info))
	if r.Current {
		info = palette.Fg(style.AccentText, icon.Current.String()) + " " + info
	}

	room = max(0, room-ansi.StringWidth(lead)-ansi.StringWidth(info))
	title := ansi.Truncate(r.Title, max(0, room-1), style.Ellipsis)

	return lead + PadRight(palette.Bold(style.TextMuted, title), room) + info
}
