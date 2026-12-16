package dialog

import (
	"slices"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/style"
)

const (
	// chrome is what a picker spends besides its list: border, title, blank, input, blank, list margin, help.
	chrome        = 8
	chromeNoInput = 6

	placeholder = "Type to filter"

	detailSep = " " + style.DetailSeparator + " "
	minParts  = 2

	promptCells = 3 // " > "
	cursorCells = 1
	minTabs     = 2 // a single view needs no tab strip
)

// Modal keeps what a dialog remembers between frames: its scroll position, reset when PiG shows another node.
type Modal struct {
	TabHover string
	id       string
	scroll   Scroll

	// Hover is the id of the item under the pointer, set before each draw.
	Hover string

	// Query, when set, is the filter row's text with its cursor and selection; PiG's own query is then ignored.
	Query *Input

	// Swatches maps an item id to the coloured blocks drawn at the end of its row (style.Swatch).
	Swatches map[string]string
}

// Selector draws a PiG selector as Crush's picker dialog, centred in area.
func (m *Modal) Selector(palette style.Palette, id string, sel fe.Selector, area Area) Block {
	list := make([]Row, 0, len(sel.Items))
	ids := make([]string, 0, len(sel.Items))

	for _, item := range sel.Items {
		list = append(list, Row{
			Title:  strings.Repeat("  ", item.Depth) + item.Label,
			Note:   mark(item),
			Info:   providerLast(item.Detail),
			Swatch: m.Swatches[item.ID],
			Match:  Matches(item.Label, sel.Query),
		})
		ids = append(ids, item.ID)
	}

	selected := slices.IndexFunc(sel.Items, func(item fe.SelectorItem) bool { return item.ID == sel.Selected })
	hints := []Hint{HintChoose, {KeyEnter, "select"}}

	if len(sel.Tabs) >= minTabs {
		hints = append(hints, Hint{"tab", "switch"})
	}

	hints = append(hints, HintClose)

	return m.picker(palette, id, permission(palette, picker{
		node:       id,
		ids:        ids,
		title:      sel.Title,
		info:       radios(palette, sel.Tabs, sel.Tab),
		heading:    notes(palette, sel),
		searchable: sel.Searchable,
		query:      sel.Query,
		rows:       list,
		selected:   selected,
		loading:    sel.Loading,
		hints:      hints,
	}), area)
}

// Settings draws PiG's settings list the same way, each value in the info column, centred in area.
func (m *Modal) Settings(palette style.Palette, id string, set fe.Settings, area Area) Block {
	list := make([]Row, 0, len(set.Items))
	ids := make([]string, 0, len(set.Items))

	for _, item := range set.Items {
		list = append(list, Row{Title: item.Label, Info: item.Value, Match: Matches(item.Label, set.Query)})
		ids = append(ids, item.ID)
	}

	selected := slices.IndexFunc(set.Items, func(item fe.Setting) bool { return item.ID == set.Selected })

	return m.picker(palette, id, picker{
		node:       id,
		ids:        ids,
		title:      "Settings",
		searchable: set.Searchable,
		query:      set.Query,
		rows:       list,
		selected:   selected,
		hints:      []Hint{HintChoose, {KeyEnter, "change"}, HintClose},
	}, area)
}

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
}

//nolint:cyclop,funlen,gocognit // the shared picker assembles optional chrome and list states in one place
func (m *Modal) picker(palette style.Palette, id string, p picker, area Area) Block {
	if m.id != id {
		m.id, m.scroll = id, Scroll{}
	}

	width := max(0, min(MaxWidth, area.W))
	inner := max(0, width-BorderCells)

	space := chromeNoInput
	if p.searchable {
		space = chrome
	}

	compact := p.settings && area.Rows <= chrome+len(p.heading)+2
	if compact {
		space--
	}

	space += len(p.heading)

	limit := min(MaxHeight, area.Rows)
	if p.settings {
		limit = max(1, area.Rows-BorderCells)
	}

	below := p.below
	if p.settings {
		if len(below) == 0 {
			below = []string{""}
		}

		room := max(1, limit-space-1)
		if len(below) > room {
			below = below[:room]
		}
	}

	space += len(below)

	height := min(len(p.rows), max(1, limit-space))
	if p.settings {
		height = max(1, limit-space)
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

	for _, note := range p.heading {
		parts = append(parts, ansi.Truncate(note, inner, style.Ellipsis))
	}

	switch {
	case p.loading && len(p.rows) == 0:
		parts = append(parts, palette.Fg(style.FgMostSubtle, " "+style.Spinner+" Loading"))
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
		Title:     p.title,
		TitleInfo: p.info,
		Parts:     []string{strings.Join(parts, "\n")},
		Help:      HelpLine(palette, p.hints, inner),
	})

	x, y := Place("", area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y, List: p.hit(listTop, offset, height)}
}

// blankRows are n empty rows, padding a settings list to its steady height.
func blankRows(n int) []string {
	if n <= 0 {
		return nil
	}

	rows := make([]string, n)

	return rows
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
		if row.Header {
			ids[i] = ""
		}
	}

	return &ListHit{
		Node: p.node, Top: top, Items: ids, Selected: p.selected,
		Rows: ids[offset:min(len(ids), offset+height)],
	}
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

		return prompt + "\x1b[7m \x1b[27m" + hint
	}

	return prompt + in.view(palette, max(0, width-promptCells))
}

// mark is the check of the current choice, drawn before the detail so the detail column ends every row alike.
// providerLast moves the first part of a detail written "provider · marker" to the end, so the provider is always the
// last thing on the row: "openrouter · default" reads "default · openrouter".
func providerLast(detail string) string {
	parts := strings.Split(detail, detailSep)
	if len(parts) < minParts {
		return detail
	}

	return strings.Join(slices.Concat(parts[1:], parts[:1]), detailSep)
}

func mark(item fe.SelectorItem) string {
	if item.Checked {
		return style.Check
	}

	return ""
}

// notes are the lines between the title and the list: the description, the status, and an open confirm question.
func notes(palette style.Palette, sel fe.Selector) []string {
	var out []string

	for _, text := range []string{sel.Description, sel.Status} {
		if text != "" {
			out = append(out, palette.Fg(style.FgSubtle, " "+text))
		}
	}

	if sel.Confirm != "" {
		out = append(out, palette.Fg(style.Warning, " "+sel.Confirm+" (y/n)"))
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
		glyph := style.RadioOff
		if tab.ID == current {
			glyph = style.RadioOn
		}

		parts = append(parts, palette.Fg(style.FgSubtle, " "+glyph+" "+tab.Label))
	}

	return strings.Join(parts, " ")
}
