package dialog

import (
	"cmp"
	"slices"
	"strings"

	"github.com/8-six/piglin/extensions/pig-kit/icon"
	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/states"
	"github.com/8-six/piglin/frontend/style"
)

// picker is everything a list dialog shows.
type picker struct {
	node        string
	ids         []string // item id of each row
	title, info string
	heading     []string
	searchable  bool
	query       string
	rows        []Row
	selected    int
	loading     bool
	hints       []Hint
	away        bool // the keys are elsewhere, so the cursor rests
	settings    bool
	below       []string
	tallest     int // the rows of the longest settings tab, so the dialog keeps its height
	most        int // the widest the dialog gets, 0 for the shared width
	side        *sideList
	steady      bool // the list is as tall as it can be from the start: its rows are still being read
}

// hit describes the drawn rows for clicks; listTop is the first row among the parts, -1 when no list shows, and group
// the header on the first row.
func (p picker) hit(listTop, offset, height, group int) *ListHit {
	if listTop < 0 {
		return nil
	}

	top := listTop + 1 // the top border
	if p.title != "" {
		top = listTop + FrameTop - 1 // Render absorbs the first blank part into the frame spacer.
	}

	ids := slices.Clone(p.ids)
	for i, row := range p.rows {
		if row.Header && row.Fold == FoldNone {
			ids[i] = ""
		}
	}

	rows := slices.Clone(ids[offset:min(len(ids), offset+height)])
	if group >= 0 {
		rows[0] = ids[group]
	}

	return &ListHit{Node: p.node, Top: top, Items: ids, Selected: p.selected, Rows: rows}
}

// providerLast moves the first part of a detail, the provider, to its end.
func providerLast(detail string) string {
	parts := strings.Split(detail, detailSep)
	if len(parts) < minParts {
		return detail
	}

	return strings.Join(slices.Concat(parts[1:], parts[:1]), detailSep)
}

// notes are the lines between the title and the list, wrapped to width with the padding on each side: the description,
// the status, and an open confirm question.
func notes(palette style.Palette, sel fe.Selector, width int) []string {
	var out []string

	add := func(token style.Token, text string) {
		for line := range strings.Lines(text) {
			for _, row := range Wrap(palette, token, line, width-padCells) {
				out = append(out, side+row)
			}
		}
	}

	add(style.TextMuted, sel.Description)
	add(style.TextMuted, sel.Status)

	if sel.Confirm != "" {
		add(style.Warning, sel.Confirm+" (y/n)")
	}

	return out
}

// scopes are the views of a list, right of its title, the open one marked as an open tab is.
func scopes(palette style.Palette, tabs []fe.SelectorTab, current string) string {
	if len(tabs) < minTabs {
		return ""
	}

	parts := make([]string, 0, len(tabs))

	for _, tab := range tabs {
		if tab.ID == current {
			parts = append(parts, style.Underline(palette.Bold(style.AccentText, tab.Label)))
		} else {
			parts = append(parts, palette.Fg(style.TextMuted, tab.Label))
		}
	}

	return strings.Join(parts, "  ")
}

// Prompt is a dialog that asks for one line of text, such as a session's new name.
type Prompt struct {
	Title string
	Input Input
	Hints []Hint
}

// barCells is the scrollbar and the cell of padding after it, as in a scrolled page.
const barCells = 2

// minSettingRows is the fewest rows a settings list keeps beside a long description.
const minSettingRows = 2

//nolint:cyclop,funlen,gocognit // the shared picker assembles optional chrome and list states in one place
func (m *Modal) picker(palette style.Palette, id string, p picker, area Area) Block {
	if m.id != id {
		m.id, m.scroll, m.tallest = id, Scroll{}, 0
	}

	if last := len(p.hints) - 1; p.query != "" && last >= 0 { // esc clears the filter before it closes
		p.hints = append(slices.Clone(p.hints[:last]), HintClear)
	}

	width := capWidth(area, cmp.Or(p.most, MaxWidth))
	inner := max(0, width-BorderCells)
	column := max(0, inner-p.side.cells()) // of the list

	space := chromeNoInput
	if p.searchable {
		space = chrome
	}

	compact := p.settings && area.Full
	if compact {
		space--
	}

	if len(p.heading) > 0 && !area.Full {
		p.heading = append(p.heading, "")
	}

	space += len(p.heading)

	limit := min(max(MaxHeight, area.Rows/halves), area.Rows-topGap(area))

	below := p.below
	height := min(len(p.rows), max(1, limit-space-len(below)))

	if p.settings {
		limit = area.Rows - topGap(area)
		if !area.Full {
			limit -= BorderCells
		}

		// The list and the description share a steady height, so the dialog keeps its size as the cursor moves.
		steady := min(max(p.tallest, len(p.rows), 1)+DescriptionLines+1, max(minSettingRows+1, limit-space))
		below = below[:min(len(below), steady-minSettingRows)]
		height = steady - len(below)
	}

	if p.searchable && !p.settings { // the dialog keeps the height it opened with while the filter hides rows
		most := max(1, limit-space-len(below))
		if p.steady {
			m.tallest = most
		}

		m.tallest = min(max(m.tallest, height), most)
	}

	offset, group := m.follow(p.rows, p.selected, height)

	for i := range p.rows {
		p.rows[i].Hover = m.Hover != "" && p.ids[i] == m.Hover
	}

	var parts []string

	listTop := -1

	if p.searchable {
		parts = append(parts, "", m.filter(palette, p.query, inner), "")
	} else {
		parts = append(parts, "")
	}

	parts = append(parts, p.heading...)
	body := len(parts)

	switch {
	case p.loading && len(p.rows) == 0:
		parts = append(parts, side+states.Loading(palette, icon.Running.String(), "Loading"))
		parts = append(parts, blankRows(max(height, m.tallest)-1)...)
	case len(p.rows) == 0:
		parts = append(parts, side+palette.Bold(style.Text, "No matches"))
		if p.settings || p.searchable {
			parts = append(parts, blankRows(max(height, m.tallest)-1)...)
		}
	default:
		listTop = len(parts)

		shown := p.rows
		if group >= 0 {
			shown = slices.Clone(p.rows)
			shown[offset] = p.rows[group]
		}

		list := list(palette, shown, cursor{at: p.selected, away: p.away}, offset, height, column, p.settings || p.searchable)
		if p.settings || p.searchable {
			list = append(list, blankRows(max(height, m.tallest)-len(list))...)
		}

		parts = append(parts, list...)
	}

	parts = append(parts, below...)
	p.side.beside(palette, parts[body:], column)

	if !compact {
		parts = append(parts, "")
	}

	lines := Render(palette, width, Frame{
		Title: p.title, Meta: p.info, Parts: []string{strings.Join(parts, "\n")},
		Help: HelpLine(palette, p.hints, inner),
	})

	x, y := Place("", area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y, List: p.hit(listTop, offset, height, group)}
}

// follow moves the window of height rows to the selected one. It returns the first row, and the header to show in its
// place when that row is in a group whose name has scrolled away, else -1.
func (m *Modal) follow(rows []Row, selected, height int) (offset, group int) {
	offset = m.scroll.Follow(len(rows), selected, height)

	group = groupAbove(rows, offset)
	if group < 0 || height < minStickyRows {
		return offset, -1
	}

	if selected == offset { // the name would cover the cursor
		m.scroll.Offset--
		offset--
	}

	if group == offset {
		return offset, -1
	}

	return offset, group
}

// minStickyRows is the least height of a list that keeps the name of a scrolled group on its first row.
const minStickyRows = 3

// groupAbove is the header of the group that the row at offset is in, -1 when that row is a header or has none.
func groupAbove(rows []Row, offset int) int {
	if offset >= len(rows) || rows[offset].Header {
		return -1
	}

	for i := offset - 1; i >= 0; i-- {
		if rows[i].Header && rows[i].Title != "" {
			return i
		}
	}

	return -1
}

// Matches returns the rune indexes of text that spell query as a case-insensitive subsequence, or nil when it does not.
func Matches(text, query string) []int {
	if query == "" {
		return nil
	}

	_, match, _ := Fuzzy(text, query)

	return match
}

// topGap is the row a floating dialog leaves free above it.
func topGap(area Area) int {
	if area.Full {
		return 0
	}

	return 1
}

// List paints the rows in a window of height rows at offset, with a scrollbar column when they overflow.
func List(palette style.Palette, rows []Row, selected, offset, height, width int) []string {
	return list(palette, rows, cursor{at: selected}, offset, height, width, false)
}

// cursor is the selected row of a list, and whether the keys are elsewhere.
type cursor struct {
	at   int
	away bool
}

// list is List; reserved keeps the scrollbar's column when all rows show, for a tab or a filter that changes how many.
//
//nolint:revive // reserved is part of the layout
func list(palette style.Palette, rows []Row, sel cursor, offset, height, width int, reserved bool) []string {
	bar := style.Scrollbar{Total: len(rows), View: height, Offset: offset}.Cells(palette)
	rowWidth := width

	if bar != nil || reserved {
		rowWidth -= barCells
	}

	end := min(len(rows), offset+height)
	out := make([]string, 0, height)
	dots := slices.ContainsFunc(rows, func(r Row) bool { return r.Current && !r.Header })

	for i := offset; i < end; i++ {
		state := blurred

		switch {
		case i == sel.at && sel.away:
			state = resting
		case i == sel.at:
			state = focused
		default:
		}

		row := rows[i]
		row.dotColumn = dots

		line := row.paint(palette, rowWidth, state)
		if bar != nil {
			line += bar[i-offset] + " "
		} else if reserved {
			line += strings.Repeat(" ", barCells)
		}

		out = append(out, line)
	}

	return out
}

// filter is the filter field: a prompt, the query or the placeholder, and the cursor, on a surface.
func (m *Modal) filter(palette style.Palette, query string, width int) string {
	in := Input{Text: query, Cursor: len([]rune(query)), Anchor: len([]rune(query))}
	if m.Query != nil {
		in = *m.Query
	}

	return field(palette, in, placeholder, width)
}

// field is a one-line text field across an overlay's text column.
func field(palette style.Palette, in Input, hint string, width int) string {
	strip := max(0, width-padCells)
	room := max(0, strip-promptCells)
	text := in.view(palette, room)

	if in.Text == "" {
		text = style.Reverse(" ") + ansi.Truncate(palette.Fg(style.TextSubtle, hint), max(0, room-cursorCells), "")
	}

	prompt := " " + palette.Fg(style.AccentText, icon.Prompt.String()) + " "

	return side + palette.Panel(style.Surface, prompt+text, strip)
}
