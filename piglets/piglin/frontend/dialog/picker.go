package dialog

import (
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
	dim         bool // the rows recede: the keys are elsewhere
	settings    bool
	below       []string
	tallest     int // the rows of the longest settings tab, so the dialog keeps its height
}

// rowPalette is the palette the rows are painted in: receded while the keys are elsewhere.
func (p picker) rowPalette(palette style.Palette) style.Palette {
	if p.dim {
		return palette.Recede()
	}

	return palette
}

// hit describes the drawn rows for clicks; listTop is the first row among the parts, -1 when no list shows.
func (p picker) hit(listTop, offset, height int) *ListHit {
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

	return &ListHit{
		Node: p.node, Top: top, Items: ids, Selected: p.selected, Rows: ids[offset:min(len(ids), offset+height)],
	}
}

// mark is the check of the current choice, drawn before the detail so the detail column ends every row alike.
func providerLast(detail string) string {
	parts := strings.Split(detail, detailSep)
	if len(parts) < minParts {
		return detail
	}

	return strings.Join(slices.Concat(parts[1:], parts[:1]), detailSep)
}

func mark(item fe.SelectorItem) string {
	if item.Checked {
		return icon.Done.String()
	}

	return ""
}

// notes are the lines between the title and the list, wrapped to width with a blank cell on each side: the description,
// the status, and an open confirm question.
func notes(palette style.Palette, sel fe.Selector, width int) []string {
	var out []string

	add := func(token style.Token, text string) {
		for line := range strings.Lines(text) {
			for _, row := range Wrap(palette, token, line, width-padCells) {
				out = append(out, " "+row)
			}
		}
	}

	add(style.FgSubtle, sel.Description)
	add(style.FgSubtle, sel.Status)

	if sel.Confirm != "" {
		add(style.Warning, sel.Confirm+" (y/n)")
	}

	return out
}

// radios is the tab strip Crush puts right of the commands title: a filled radio for the open tab.
func radios(palette style.Palette, tabs []fe.SelectorTab, current string) string {
	if len(tabs) < minTabs {
		return ""
	}

	parts := make([]string, 0, len(tabs))

	for _, tab := range tabs {
		glyph := icon.Pending.String()
		if tab.ID == current {
			glyph = icon.Current.String()
		}

		parts = append(parts, palette.Fg(style.FgSubtle, " "+glyph+" "+tab.Label))
	}

	return strings.Join(parts, " ")
}

// Prompt is a dialog that asks for one line of text, such as a session's new name.
type Prompt struct {
	Title string
	Input Input
	Hints []Hint
}

// minSettingRows is the fewest rows a settings list keeps beside a long description.
const minSettingRows = 2

//nolint:cyclop,funlen,gocognit // the shared picker assembles optional chrome and list states in one place
func (m *Modal) picker(palette style.Palette, id string, p picker, area Area) Block {
	if m.id != id {
		m.id, m.scroll = id, Scroll{}
	}

	width := frameWidth(area)
	inner := max(0, width-BorderCells)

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

	limit := min(max(MaxHeight, area.Rows/halves), area.Rows)

	below := p.below
	height := min(len(p.rows), max(1, limit-space-len(below)))

	if p.settings {
		limit = area.Rows
		if !area.Full {
			limit -= BorderCells
		}

		// The list and the description share a steady height, so the dialog keeps its size as the cursor moves.
		steady := min(max(p.tallest, len(p.rows), 1)+DescriptionLines+1, max(minSettingRows+1, limit-space))
		below = below[:min(len(below), steady-minSettingRows)]
		height = steady - len(below)
	}

	offset := m.scroll.Follow(len(p.rows), p.selected, height)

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

	switch {
	case p.loading && len(p.rows) == 0:
		parts = append(parts, " "+states.Loading(palette, icon.Running.String(), "Loading"))
		parts = append(parts, blankRows(height-1)...)
	case len(p.rows) == 0:
		parts = append(parts, palette.Fg(style.FgMostSubtle, " No matches."))
		if p.settings {
			parts = append(parts, blankRows(height-1)...)
		}
	default:
		listTop = len(parts)

		list := List(p.rowPalette(palette), p.rows, p.selected, offset, height, inner)
		if p.settings && len(list) < height {
			list = append(list, blankRows(height-len(list))...)
		}

		parts = append(parts, list...)
	}

	parts = append(parts, below...)

	if !compact {
		parts = append(parts, "")
	}

	lines := Render(palette, width, Frame{
		Title: p.title, TitleInfo: p.info, Parts: []string{strings.Join(parts, "\n")},
		Help: HelpLine(palette, p.hints, inner),
	})

	x, y := Place("", area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y, List: p.hit(listTop, offset, height)}
}

// Matches returns the rune indexes of text that spell query as a case-insensitive subsequence, or nil when it does not.
func Matches(text, query string) []int {
	if query == "" {
		return nil
	}

	_, match, _ := Fuzzy(text, query)

	return match
}

// List paints the rows in a window of height rows at offset, with a scrollbar column when they overflow.
func List(palette style.Palette, rows []Row, selected, offset, height, width int) []string {
	bar := style.Scrollbar{Total: len(rows), View: height, Offset: offset}.Cells(palette, false)
	rowWidth := width

	if bar != nil {
		rowWidth -= 2 // the bar and the cell of padding after it, as in a scrolled page
	}

	end := min(len(rows), offset+height)
	out := make([]string, 0, height)
	dots := slices.ContainsFunc(rows, func(r Row) bool { return r.Current })

	for i := offset; i < end; i++ {
		state := blurred
		if i == selected {
			state = focused
		}

		row := rows[i]
		row.dotColumn = dots

		line := row.paint(palette, rowWidth, state)
		if bar != nil {
			line += bar[i-offset] + " "
		}

		out = append(out, line)
	}

	return out
}

// filter is the filter row: a prompt, the query or the placeholder, and the cursor.
func (m *Modal) filter(palette style.Palette, query string, width int) string {
	prompt := " " + palette.Fg(style.Primary, ">") + " "

	in := Input{Text: query, Cursor: len([]rune(query)), Anchor: len([]rune(query))}
	if m.Query != nil {
		in = *m.Query
	}

	if in.Text == "" {
		hint := ansi.Truncate(palette.Fg(style.FgMostSubtle, placeholder), max(0, width-promptCells-cursorCells), "")

		return prompt + style.Reverse(" ") + hint
	}

	return prompt + in.view(palette, max(0, width-promptCells))
}
