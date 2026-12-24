package dialog

import (
	"cmp"
	"slices"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

const (
	// chrome is what a picker spends besides its list: border, title, blank, input, blank, list margin, help.
	chrome        = 8
	chromeNoInput = 6

	placeholder = "Type to filter"

	detailSep = " " + style.DetailSeparator + " "
	minParts  = 2

	promptCells = 3 // " › "
	cursorCells = 1
	minTabs     = 2 // a single view needs no tab strip
)

// Modal keeps what a dialog remembers between frames: its scroll position, reset when PiG shows another node.
type Modal struct {
	TabHover string
	id       string
	scroll   Scroll
	tallest  int // the most rows the open list has had

	// Hover is the id of the item under the pointer, set before each draw.
	Hover string

	// Query, when set, is the filter row's text with its cursor and selection; PiG's own query is then ignored.
	Query *Input

	// Refuse is set while the focus of a question is on Cancel.
	Refuse bool
}

// Reset forgets the dialog drawn before, for one that opens under the same id.
func (m *Modal) Reset() { m.id = "" }

// Selector draws a PiG selector as Crush's picker dialog, centred in area.
func (m *Modal) Selector(palette style.Palette, id string, sel fe.Selector, area Area) Block {
	if sel.Confirm != "" {
		return m.confirmSelector(palette, id, sel, area)
	}

	list := make([]Row, 0, len(sel.Items))
	ids := make([]string, 0, len(sel.Items))

	numbered := Numbered(sel)

	for i, item := range sel.Items {
		before := strings.Repeat("  ", item.Depth)
		if numbered {
			before += strconv.Itoa(i+1) + ". "
		}

		match := Matches(item.Label, sel.Query)
		for j := range match {
			match[j] += len(before) // all of it is ASCII, a byte a rune
		}

		list = append(list, Row{Title: before + item.Label, Info: providerLast(item.Detail), Match: match})
		ids = append(ids, item.ID)
	}

	for i := len(sel.Items) - 1; i >= 0; i-- { // the session tree checks the whole branch: its last entry is current
		if sel.Items[i].Checked {
			list[i].Current = true

			break
		}
	}

	selected := slices.IndexFunc(sel.Items, func(item fe.SelectorItem) bool { return item.ID == sel.Selected })

	helpHints := []Hint{HintChoose, {KeyEnter, hintSelect}}
	if numbered {
		helpHints = []Hint{{"1-" + strconv.Itoa(len(sel.Items)), hintAnswer}, HintChoose, {KeyEnter, hintSelect}}
	}

	if len(sel.Tabs) >= minTabs {
		helpHints = append(helpHints, HintTabs)
	}

	helpHints = append(helpHints, HintClose)

	return m.picker(palette, id, picker{
		node: id, ids: ids, title: plainTitle(sel.Title), info: scopes(palette, sel.Tabs, sel.Tab),
		heading:    notes(palette, sel, frameWidth(area)-BorderCells),
		searchable: sel.Searchable, query: sel.Query, rows: list, selected: selected, loading: sel.Loading,
		hints: helpHints,
	}, area)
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
		node: id, ids: ids, title: "Settings", searchable: set.Searchable, query: set.Query, rows: list,
		selected: selected, hints: []Hint{HintChoose, {KeyEnter, "change"}, HintClose},
	}, area)
}

// Prompt draws p in the shared dialog frame, centred in area.
func (m *Modal) Prompt(palette style.Palette, id string, p Prompt, area Area) Block {
	if m.id != id {
		m.id, m.scroll, m.tallest = id, Scroll{}, 0
	}

	width := frameWidth(area)
	inner := max(0, width-BorderCells)
	row := field(palette, p.Input, "", inner)
	lines := Render(palette, width, Frame{
		Title: p.Title, Parts: []string{"", row, ""}, Help: HelpLine(palette, p.Hints, inner),
	})

	x, y := Place("", area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

// withoutSpare is rows without the blank ones at the end, as every row counts on a short terminal.
func withoutSpare(rows []string) []string {
	for len(rows) > 1 && strings.TrimSpace(ansi.Strip(rows[len(rows)-1])) == "" {
		rows = rows[:len(rows)-1]
	}

	return rows
}

// Tabs draws t as Crush's picker dialog with a tab strip under the title, centred in area.
func (m *Modal) Tabs(palette style.Palette, id string, t Tabs, area Area) Block {
	ids := make([]string, len(t.Rows))
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}

	side := t.sideList(m.TabHover)
	width := max(0, capWidth(area, cmp.Or(t.Most, MaxWidth))-BorderCells-side.cells())
	strip, spans := TabStrip(palette, t.Names, t.Current, t.Done, t.OnTabs, width, m.TabHover)

	var heading []string
	if len(t.Names) > 0 && side == nil {
		heading = []string{strip, TabTrack(palette, spans[min(max(t.Current, 0), len(spans)-1)], width)}
		if area.Full {
			heading = heading[:1]
		}
	}

	statusToken := style.TextSubtle
	description := t.Note

	if t.Status != "" {
		statusToken, description = style.Warning, t.Status
	}

	below := descriptionBox(palette, description, width, statusToken)
	if area.Full {
		below = withoutSpare(below)
	}

	query := ""
	m.Query = t.Filter

	if t.Filter != nil {
		query = t.Filter.Text
	}

	block := m.picker(palette, id, picker{
		ids: ids, title: t.Title, heading: heading, searchable: t.Filter != nil, query: query, rows: t.Rows,
		selected: t.Selected, hints: t.Hints, away: t.OnTabs, settings: true, below: below, tallest: t.Tallest,
		most: t.Most, side: side,
	}, area)

	// The tab strip follows the title and the filter.
	block.TabRow = FrameTop
	if t.Title == "" {
		block.TabRow--
	}

	if t.Filter != nil {
		block.TabRow += 2
	}

	if side != nil {
		block.TabRows, block.Tabs = side.hits(block.TabRow)

		return block
	}

	block.Tabs = pastBorder(spans)

	return block
}

// pastBorder moves the cells of a tab strip right of the dialog's border; a hidden tab has none.
func pastBorder(spans [][2]int) [][2]int {
	for i := range spans {
		if spans[i][1] > spans[i][0] {
			spans[i][0]++
			spans[i][1]++
		}
	}

	return spans
}

// blankRows are n empty rows, padding a settings list to its steady height.
func blankRows(n int) []string {
	if n <= 0 {
		return nil
	}

	rows := make([]string, n)

	return rows
}

// confirmSelector draws PiG's yes/no selector as the confirm dialog.
func (m *Modal) confirmSelector(palette style.Palette, id string, sel fe.Selector, area Area) Block {
	var parts []string

	for _, text := range []string{sel.Description, sel.Confirm} {
		text = strings.TrimSpace(text)
		if text != "" && !slices.Contains(parts, text) {
			parts = append(parts, text)
		}
	}

	title := sel.Title
	if title == "" {
		title = "Confirm"
	}

	c := Confirm{Title: title, Text: strings.Join(parts, "\n\n"), Yes: "Confirm", OnYes: !m.Refuse}

	return m.Confirm(palette, id, c, area)
}

// titles are PiG's titles as this frontend writes one: a capital on the first word only, and no colon.
//
//nolint:gochecknoglobals // a fixed table
var titles = map[string]string{
	"Session Tree": "Session tree", "Fork from Message": "Fork from message",
	"Model Configuration": "Model configuration", "Select provider to configure:": "Select provider",
	"Select authentication method:":   "Select sign-in method",
	"Resume Session (All)":            "Resume session (all)",
	"Resume Session (Current Folder)": "Resume session (this folder)",
}

func plainTitle(title string) string { return cmp.Or(titles[title], title) }
