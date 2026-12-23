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
	// Current marks the active or current item: a ● indicator replaces the leading space, or follows ▸ when selected.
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
	// Edit, when set, replaces Info with a text input and paints the row in the primary colour.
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

// star is the pin marker of a row.
func (r Row) star(palette style.Palette, state rowState) string {
	lit := state == focused || r.Hover

	switch {
	case r.Pin == PinNone:
		return ""
	case r.Pin == PinOn && state == focused:
		return icon.Pinned.Lead()
	case r.Pin == PinOn:
		return palette.Fg(style.Warning, icon.Pinned.String()) + " "
	case lit && state == focused:
		return icon.Unpinned.Lead()
	case lit:
		return palette.Fg(style.FgMostSubtle, icon.Unpinned.String()) + " "
	default:
		return strings.Repeat(" ", PinCells)
	}
}

// split fits title and info into a row.
func split(title, info string, width, slide int) (cutTitle, cutInfo string, gap int) {
	line := max(0, width-padCells)

	infoWidth := 0

	if info != "" {
		if limit := line / halves; ansi.StringWidth(info)+2 > limit {
			info = slideText(info, max(0, limit-padCells), slide)
		}

		cutInfo = " " + info + " "
		infoWidth = ansi.StringWidth(cutInfo)
	}

	room := line - infoWidth
	if slide > 0 && info != "" {
		room-- // a scrolling title keeps one cell clear of the info column
	}

	cutTitle = slideText(title, max(0, room), slide)

	return cutTitle, cutInfo, max(0, line-ansi.StringWidth(cutTitle)-infoWidth)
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
)

// paint draws a row exactly width cells wide; the selected one is primary with onPrimary text.
func (r Row) paint(palette style.Palette, width int, state rowState) string {
	if r.Header && r.Title == "" { // a blank row between sections
		return strings.Repeat(" ", width)
	}

	if r.Header {
		return r.paintHeader(palette, width, state)
	}

	if r.Edit != nil {
		return r.paintEdit(palette, width)
	}

	title, info := underline(r.Title, r.Match), r.Info
	info = r.taggedInfo(palette, info, width, state)
	tag, note := r.Tag, r.Note

	if state != focused {
		title, info = r.base(palette, title), r.subtle(palette, info)
		tag, note = palette.Fg(style.FgMostSubtle, tag), r.subtle(palette, note)
	}

	if tag != "" {
		title += " " + tag
	}

	info = joinNote(note, info)

	star := r.star(palette, state)
	width -= ansi.StringWidth(star)

	if r.Modified {
		marker := r.subtle(palette, " *")
		_, cutInfo, _ := split("", info, width, 0)
		room := max(0, width-padCells-ansi.StringWidth(cutInfo)-ansi.StringWidth(" *"))
		title = ansi.Truncate(title, room, style.Ellipsis) + marker
	}

	lead := r.lead(palette, state)

	title, info, gap := split(title, info, max(0, width-ansi.StringWidth(lead)+1), r.Slide)
	title = star + title

	if state == focused {
		return palette.Fill(style.SelBg, style.SelFg, lead+title+strings.Repeat(" ", gap)+info+" ")
	}

	return lead + title + strings.Repeat(" ", gap) + info + " "
}

// RowGutter is the cells before a row's title.
const RowGutter = 3

// lead is the gutter, the same width on every row so titles never shift.
func (r Row) lead(palette style.Palette, state rowState) string {
	cursor := " "
	if state == focused {
		cursor = icon.Cursor.String()
	}

	lead := " " + cursor + " "

	switch {
	case r.Current && state == focused:
		lead += icon.Current.Lead()
	case r.Current:
		lead += palette.Fg(style.Primary, icon.Current.String()) + " "
	case r.dotColumn:
		lead += "  "
	default:
	}

	return lead
}

// taggedInfo inserts the marker only when the entire detail still fits.
func (r Row) taggedInfo(palette style.Palette, info string, width int, state rowState) string {
	if r.InfoTag == "" {
		return info
	}

	if ansi.StringWidth(joinNote(r.Note, info))+ansi.StringWidth(r.InfoTag)+1 > max(0, width-padCells)/halves-padCells {
		return info
	}

	tag := r.InfoTag
	if state != focused {
		tag = palette.Fg(style.FgMostSubtle, tag)
	}

	first, rest, found := strings.Cut(info, " ")
	if !found {
		return strings.TrimSpace(info + " " + tag)
	}

	return strings.TrimSpace(first + " " + tag + " " + rest)
}

// joinNote puts the marker before the info: a check and a space, a word and a dot.
func joinNote(note, info string) string {
	switch {
	case note == "" || info == "":
		return note + info
	case ansi.Strip(note) == icon.Done.String():
		return note + " " + info
	default:
		return note + " " + style.DetailSeparator + " " + info
	}
}

// paintEdit draws a row whose value is being typed: the title in primary, the input in the right half.
func (r Row) paintEdit(palette style.Palette, width int) string {
	line := max(0, width-padCells)
	field := r.Edit.view(palette, max(1, line/halves))
	title := ansi.Truncate(r.Title, max(0, line-ansi.StringWidth(field)-1), style.Ellipsis)
	gap := max(1, line-ansi.StringWidth(title)-ansi.StringWidth(field))

	return " " + palette.Fg(style.Primary, title) + strings.Repeat(" ", gap) + field + " "
}

// paintHeader draws a section label: its fold marker, its title, a rule and its info.
func (r Row) paintHeader(palette style.Palette, width int, state rowState) string {
	title := r.Title

	switch r.Fold { //nolint:exhaustive // a section that cannot close has no marker
	case FoldOpen:
		title = icon.Open.Lead() + title
	case FoldClosed:
		title = icon.Closed.Lead() + title
	default:
	}

	info := joinNote(r.Note, r.Info)
	if info != "" {
		info = " " + info + " " // ends in the info column of the rows
	}

	room := max(0, width-padCells-ansi.StringWidth(info))
	title = ansi.Truncate(title, max(0, room-1), style.Ellipsis)

	switch {
	case state == focused:
		return palette.Fill(style.SelBg, style.SelFg, " "+PadRight(title, room)+info+" ")
	case r.Hover:
		rest := strings.TrimPrefix(ansi.Strip(SectionHeader(palette, title, room)), title)

		return " " + palette.FgHover(style.FgBase, title) + palette.Fg(style.Separator, rest) + r.subtle(palette, info) + " "
	default:
		return " " + SectionHeader(palette, title, room) + palette.Fg(style.TextMuted, info) + " "
	}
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

	return palette.Fg(style.TextMuted, s)
}

// underline marks the runes at the given indexes; indexes cut off by truncation are ignored.
func underline(text string, indexes []int) string {
	if len(indexes) == 0 {
		return text
	}

	var out strings.Builder

	for i, r := range []rune(text) {
		if slices.Contains(indexes, i) {
			_, _ = out.WriteString(style.Underline(string(r))) // writes to a [strings.Builder] cannot fail

			continue
		}

		_, _ = out.WriteRune(r) // writes to a [strings.Builder] cannot fail
	}

	return out.String()
}
