// Package dialog draws Crush's dialog chrome: a rounded frame in the theme's primary colour, a title with a diagonal
// fill, list rows and a help line, for PiG's selector, settings and overlay nodes.
package dialog

import (
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/style"
)

// Choice is a dialog of one filterable list the frontend owns, such as the model overlay.
type Choice struct {
	Title    string
	Rows     []Row
	Selected int
	// Filter is the filter row's text, with its cursor and selection.
	Filter Input
	Hints  []Hint
}

// Choose draws c as Crush's picker dialog.
func (m *Modal) Choose(palette style.Palette, id string, c Choice, area Area) Block {
	ids := make([]string, len(c.Rows))
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}

	m.Query = &c.Filter

	return m.picker(palette, id, picker{
		ids: ids, title: c.Title, searchable: true, query: c.Filter.Text, rows: c.Rows, selected: c.Selected,
		hints: c.Hints,
	}, area)
}

// Confirm is a dialog that asks a yes-or-no question and names what it acts on, such as the session to delete.
type Confirm struct {
	Title string
	Text  string
	Hints []Hint
}

// Confirm draws c in the shared dialog frame, centred in area, wrapping Text at word boundaries inside the frame.
func (m *Modal) Confirm(palette style.Palette, id string, c Confirm, area Area) Block {
	if m.id != id {
		m.id, m.scroll = id, Scroll{}
	}

	width := max(0, min(MaxWidth, area.W))
	inner := max(0, width-BorderCells)
	text := Wrap(palette, style.FgBase, c.Text, max(1, inner-padCells))

	for i := range text {
		text[i] = " " + text[i]
	}

	parts := append([]string{""}, text...)
	parts = append(parts, "")

	lines := Render(palette, width, Frame{
		Title: c.Title, Parts: parts, Help: HelpLine(palette, c.Hints, inner),
	})

	x, y := Place("", area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

// Depth is how many pages deep an overlay is: 0 on its first page, one more for each drill-down (a preview, a detail).
type Depth struct{ level int }

// Push enters a sub-page.
func (d *Depth) Push() { d.level++ }

// Back leaves one sub-page, and reports true when there was none to leave: esc on the first page closes the overlay.
func (d *Depth) Back() (closed bool) {
	if d.level == 0 {
		return true
	}

	d.level--

	return false
}

// Deep reports whether a sub-page shows.
func (d *Depth) Deep() bool { return d.level > 0 }

// Level is how many sub-pages deep the overlay is, 0 on its first page.
func (d *Depth) Level() int { return d.level }

// Reset returns to the first page.
func (d *Depth) Reset() { d.level = 0 }

const (
	// MaxWidth is the widest standard dialog, border included.
	MaxWidth = 70
	// MaxHeight is the tallest standard dialog, border included.
	MaxHeight = 20

	// BorderCells is the cells the frame's border takes across or down: one on each side.
	BorderCells = 2
	// FrameTop is the rows above a titled frame's body: the top border, the title and a blank row.
	FrameTop = 3

	halves   = 2 // centring divides the free room by this
	padCells = 2 // one cell of padding on each side of a title, row or help line
)

// Area is the column dialogs draw in: its left cell X, its width W, and the terminal rows Rows they centre against.
type Area struct {
	X, W, Rows int
}

// Frame is the content of one dialog; every part is already painted and no wider than the inner width.
type Frame struct {
	Title string
	// TitleInfo sits right of the title, such as the tab radios; it is dropped when it does not fit.
	TitleInfo string
	Parts     []string
	Help      string
}

// TitleLine is the title, a space and the diagonal fill up to width cells, the fill running from primary to secondary.
func TitleLine(palette style.Palette, title string, width int) string {
	if ansi.StringWidth(title) > width {
		return ansi.Truncate(title, width, style.Ellipsis)
	}

	fill := width - ansi.StringWidth(title) - 1
	if fill <= 0 {
		return title
	}

	return title + " " + palette.Gradient(style.Primary, style.Secondary, strings.Repeat(style.Diagonal, fill))
}

// Render draws f in a frame width cells wide, border included, and returns its rows.
func Render(palette style.Palette, width int, f Frame) []string {
	inner := max(0, width-BorderCells)

	var body []string

	if f.Title != "" {
		body = append(body, titleRow(palette, f, inner), "")
	}

	for i, part := range f.Parts {
		if i == 0 && f.Title != "" {
			part = strings.TrimPrefix(part, "\n")
			if part == "" && len(f.Parts) > 1 {
				continue
			}
		}

		body = append(body, strings.Split(part, "\n")...)
	}

	if f.Help != "" {
		body = append(body, f.Help)
	}

	edge := func(s string) string { return palette.Fg(style.Primary, s) }
	out := make([]string, 0, len(body)+BorderCells)
	out = append(out, edge(style.FrameTopLeft+strings.Repeat(style.FrameHorizontal, inner)+style.FrameTopRight))

	for _, row := range body {
		out = append(out, edge(style.FrameVertical)+PadTo(row, inner)+edge(style.FrameVertical))
	}

	return append(out, edge(style.FrameBottomLeft+strings.Repeat(style.FrameHorizontal, inner)+style.FrameBottomRight))
}

// titleRow pads the title by one cell on each side, as Crush does.
func titleRow(palette style.Palette, f Frame, inner int) string {
	room := max(0, inner-padCells)
	info := f.TitleInfo

	if info != "" && ansi.StringWidth(f.Title)+1+ansi.StringWidth(info) > room {
		info = ""
	}

	title := palette.Fg(style.Primary, f.Title)

	return " " + TitleLine(palette, title, max(0, room-ansi.StringWidth(info))) + info + " "
}

// PadTo cuts or pads row to exactly width cells.
func PadTo(row string, width int) string {
	if w := ansi.StringWidth(row); w > width {
		return ansi.Truncate(row, width, "")
	} else if w < width {
		return row + strings.Repeat(" ", width-w)
	}

	return row
}

// Place is the top-left cell of a w x h block set in area at anchor, one of Pi's overlay anchors; anything else
// centres it. Across, the block stays inside the area's column; down, it centres against the terminal rows.
func Place(anchor string, area Area, w, h int) (x, y int) {
	x, y = area.X+max(0, (area.W-w)/halves), max(0, (area.Rows-h)/halves)

	if strings.HasPrefix(anchor, "top") {
		y = 0
	} else if strings.HasPrefix(anchor, "bottom") {
		y = max(0, area.Rows-h)
	}

	if strings.HasSuffix(anchor, "left") {
		x = area.X
	} else if strings.HasSuffix(anchor, "right") {
		x = area.X + max(0, area.W-w)
	}

	return x, y
}

// Block is a drawn dialog and where it goes.
type Block struct {
	Lines []string
	X, Y  int
	// List is the clickable list of a selector or settings dialog; nil for every other block.
	List *ListHit
	// Tabs are the clickable tab labels of a tabbed dialog: the row of the block and the cell range of each label,
	// relative to the block.
	TabRow int
	Tabs   [][2]int
	// Node is the id of the extension overlay this block draws, whose component takes clicks and the wheel through
	// Env.Click and Env.Wheel; "" for every other block.
	Node string
}

// ListHit tells where a dialog's rows are and which item each one is.
type ListHit struct {
	Node     string   // id of the node to Act on; "" for a list the frontend owns, whose items are row numbers
	Top      int      // line of the block holding the first drawn row
	Rows     []string // item id of each drawn row
	Items    []string // item id of every row, drawn or not
	Selected int      // index into Items, -1 for none
}

const (
	// MaxViewerWidth is the widest a viewer overlay (skill, keybinds) gets, border included.
	MaxViewerWidth = 100

	viewerShare  = 80           // percent of the screen a viewer takes
	viewerChrome = FrameTop + 2 // help line and bottom border follow the body
	percent      = 100
)

// Size is a viewer overlay's width and height in area: 80% of it, at most MaxViewerWidth wide and never wider than the
// area's column.
func Size(area Area) (width, height int) {
	width = min(area.W, MaxViewerWidth, max(area.W*viewerShare/percent, 1))
	height = max(min(area.Rows, viewerChrome+1), area.Rows*viewerShare/percent)

	return width, height
}

// FitView is how many rows of a body of total rows an overlay shows in a screen height tall: all of them when they fit,
// so a short body makes a short dialog, and no more than the screen allows.
func FitView(total, height int) int { return max(1, min(total, height-viewerChrome)) }

// ScrollInfo is the dim "NN%" a scrolled overlay shows beside its title: how far through total rows the last shown row
// is. It is empty when everything fits.
func ScrollInfo(palette style.Palette, offset, view, total int) string {
	if total <= view {
		return ""
	}

	return palette.Fg(style.FgMostSubtle, strconv.Itoa((offset+view)*percent/total)+"%")
}

// Fuzzy scores how well query matches text as a case-insensitive subsequence, the way list filters rank their rows:
// runes that follow each other, runes that start a word and a match at the very start score higher, and every rune
// skipped between two matches costs a point.
func Fuzzy(text, query string) (score int, match []int, ok bool) {
	want := []rune(strings.ToLower(strings.ReplaceAll(query, " ", "")))
	if len(want) == 0 {
		return 0, nil, true
	}

	runes := []rune(strings.ToLower(text))
	best := math.MinInt

	for start, r := range runes {
		if r != want[0] {
			continue
		}

		s, found := fuzzyFrom(runes, want, start)
		if found != nil && s > best {
			best, match = s, found
		}
	}

	if match == nil {
		return 0, nil, false
	}

	return best, match, true
}

// Scores of [Fuzzy], in points per rune.
const (
	fuzzyMatch     = 1
	fuzzyAdjacent  = 4 // the rune right after the previous match
	fuzzyWordStart = 3 // the first rune of a word
	fuzzyPrefix    = 5 // the first rune of text
)

// fuzzyFrom matches want greedily from runes[start], which holds want's first rune, and scores the run.
func fuzzyFrom(runes, want []rune, start int) (int, []int) {
	found := make([]int, 0, len(want))
	score := 0

	for i := start; i < len(runes) && len(found) < len(want); i++ {
		if runes[i] != want[len(found)] {
			continue
		}

		score += fuzzyMatch

		switch {
		case i == 0:
			score += fuzzyPrefix + fuzzyWordStart
		case !unicode.IsLetter(runes[i-1]) && !unicode.IsDigit(runes[i-1]):
			score += fuzzyWordStart
		default:
		}

		if n := len(found); n > 0 {
			if gap := i - found[n-1] - 1; gap == 0 {
				score += fuzzyAdjacent
			} else {
				score -= gap
			}
		}

		found = append(found, i)
	}

	if len(found) < len(want) {
		return 0, nil
	}

	return score, found
}

const (
	// KeyEnter is the footer name of the enter key.
	KeyEnter = "enter"
	// KeyPages is the footer name of the page keys.
	KeyPages = "pgup/pgdn"

	// DescClose is the footer label of esc.
	DescClose = "close"
	// DescChoose is the footer label of the arrow keys.
	DescChoose = "choose"

	keyEsc     = "esc"
	keyArrows  = style.ArrowUp + "/" + style.ArrowDown
	descScroll = "scroll"
)

// Hint is one key and what it does.
type Hint struct{ Key, Desc string }

// The hints most overlays share, so a key reads the same everywhere.
//
//nolint:gochecknoglobals // fixed hints
var (
	HintChoose = Hint{keyArrows, DescChoose}
	HintScroll = Hint{keyArrows, descScroll}
	HintPages  = Hint{KeyPages, "page"}
	HintClose  = Hint{keyEsc, DescClose}
	HintBack   = Hint{keyEsc, "back"}
	HintPin    = Hint{"p", "pin"}
)

// HelpLine is the one footer builder of every overlay: the key in bold, its label dim, the pairs joined by "•", one
// cell of padding on each side.
func HelpLine(palette style.Palette, hints []Hint, width int) string {
	line, keptEsc := pack(palette, hints, width)
	if keptEsc {
		return line
	}

	for i, hint := range hints {
		if hint.Key == keyEsc {
			reordered := append([]Hint{hint}, append(append([]Hint{}, hints[:i]...), hints[i+1:]...)...)
			line, _ = pack(palette, reordered, width)

			break
		}
	}

	return line
}

// pack reports whether esc is in the result, true when there is no esc to keep.
func pack(palette style.Palette, hints []Hint, width int) (line string, keptEsc bool) {
	room := max(0, width-padCells)
	sep := " " + style.Bullet + " "
	used := 0

	var parts []string

	for _, hint := range hints {
		need := ansi.StringWidth(hint.Key + " " + hint.Desc)
		if len(parts) > 0 {
			need += ansi.StringWidth(sep)
		}

		if used+need > room {
			break
		}

		parts = append(parts, palette.Bold(style.FgMoreSubtle, hint.Key)+" "+palette.Fg(style.FgMostSubtle, hint.Desc))
		used += need
	}

	dropped := hints[len(parts):]
	keptEsc = !slices.ContainsFunc(dropped, func(h Hint) bool { return h.Key == keyEsc })

	return " " + strings.Join(parts, " "+palette.Fg(style.Separator, style.Bullet)+" "), keptEsc
}

// Input is the text of an input row with its cursor and selection, in runes.
type Input struct {
	Text           string
	Cursor, Anchor int
}

// view paints the text in width cells: the selection filled, a block cursor at the cursor, and the part of the text
// that keeps the cursor in view when it is longer than the row.
func (in Input) view(palette style.Palette, width int) string {
	runes := []rune(in.Text)
	cursor := min(max(in.Cursor, 0), len(runes))
	from, to := min(in.Anchor, cursor), max(in.Anchor, cursor)

	// Cells left of the cursor must fit with the cursor cell itself.
	start := 0
	for start < cursor && ansi.StringWidth(string(runes[start:cursor]))+1 > width {
		start++
	}

	var out strings.Builder

	for i := start; i <= len(runes); i++ {
		cell := " "
		if i < len(runes) {
			cell = string(runes[i])
		}

		switch {
		case i == cursor && from == to:
			_, _ = out.WriteString("\x1b[7m" + cell + "\x1b[27m") // writes to a [strings.Builder] cannot fail
		case i >= from && i < to:
			// Writes to a [strings.Builder] cannot fail.
			_, _ = out.WriteString(palette.Fill(style.Primary, style.OnPrimary, cell))
		case i < len(runes):
			_, _ = out.WriteString(palette.Fg(style.FgBase, cell)) // writes to a [strings.Builder] cannot fail
		default:
		}
	}

	return ansi.Truncate(out.String(), width, "")
}

// Command is what a key does in every overlay the frontend drives: the one keymap of pickers, settings and viewers.
type Command int

// The commands of Bind.
const (
	CmdNone Command = iota
	CmdUp
	CmdDown
	CmdPageUp
	CmdPageDown
	CmdTop
	CmdBottom
	CmdSelect
	CmdClose
	CmdNextTab
	CmdPrevTab
	CmdLeft
	CmdRight
)

//nolint:gochecknoglobals // the keymap
var bindings = map[keys.Name]Command{
	keys.Up: CmdUp, keys.Down: CmdDown, keys.PageUp: CmdPageUp, keys.PageDown: CmdPageDown, keys.Home: CmdTop,
	keys.End: CmdBottom, keys.Enter: CmdSelect, keys.Escape: CmdClose, keys.Left: CmdLeft, keys.Right: CmdRight,
}

// Bind is the command of a key press, CmdNone for text and every key no overlay binds.
func Bind(k keys.Key) Command {
	if k.Release {
		return CmdNone
	}

	if k.Name == keys.Tab {
		if k.Shift {
			return CmdPrevTab
		}

		return CmdNextTab
	}

	return bindings[k.Name]
}

// readingCommands are the reading keys every viewer has, as the commands they stand for.
//
//nolint:gochecknoglobals // key table
var readingCommands = map[string]Command{"j": CmdDown, "k": CmdUp, "g": CmdTop, "G": CmdBottom}

// ReadingCommand is the command of a reading key every viewer has (j, k, g, G), CmdNone for any other.
func ReadingCommand(text string) Command { return readingCommands[text] }

// PageRows is how many rows a page move steps.
const PageRows = 10

// Step is the index a move command leads to from at in a list of total rows, or -1 for an empty list. Up and down wrap
// at the ends like Crush's lists, page moves stop there, and home and end jump.
func Step(total, at int, cmd Command) int {
	if total <= 0 {
		return -1
	}

	at = min(at, total-1)

	switch cmd { //nolint:exhaustive // only the moving commands lead anywhere
	case CmdTop:
		return 0
	case CmdBottom:
		return total - 1
	case CmdUp:
		if at < 0 {
			return total - 1
		}

		return (at - 1 + total) % total
	case CmdDown:
		return (at + 1) % total
	case CmdPageUp:
		return max(at-PageRows, 0)
	case CmdPageDown:
		return min(max(at, 0)+PageRows, total-1)
	default:
		return max(at, 0)
	}
}

// StepOver is [Step] for a list with section headers: the move goes on in its direction past rows that header reports,
// so the selection only lands on rows that take it. It is -1 when every row is a header.
func StepOver(total, at int, cmd Command, header func(int) bool) int {
	at = Step(total, at, cmd)
	if at < 0 {
		return -1
	}

	step := 1
	if cmd == CmdUp || cmd == CmdPageUp || cmd == CmdBottom {
		step = -1
	}

	for checked := 0; header(at); checked++ {
		if checked == total {
			return -1
		}

		next := at + step
		if next < 0 && cmd != CmdUp {
			next = at + 1
		}

		at = (next + total) % total
	}

	return at
}

// Overlay draws an extension's component in area.
func Overlay(palette style.Palette, o fe.Overlay, area Area) Block {
	if o.Fullscreen {
		return Block{Lines: o.Lines}
	}

	if o.NonCapturing {
		x, y := Place(o.Anchor, area, o.Width, len(o.Lines))

		return Block{Lines: o.Lines, X: x, Y: y}
	}

	width := min(area.W, max(o.Width, widest(o.Lines))+BorderCells)
	lines := Render(palette, width, Frame{Parts: o.Lines})
	x, y := Place(o.Anchor, area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

func widest(lines []string) int {
	most := 0
	for _, line := range lines {
		most = max(most, ansi.StringWidth(line))
	}

	return most
}

// HighlightRow paints a selectable row using the shared list selection and hover styles.
func HighlightRow(palette style.Palette, row string, width int, focused, hovered bool) string { //nolint:revive
	row = PadRight(row, width)
	if focused {
		return palette.Fill(style.Primary, style.OnPrimary, ansi.Strip(row))
	}

	if hovered {
		return palette.FgHover(style.FgBase, ansi.Strip(row))
	}

	return row
}

// SectionHeader is "Title ─────" to width.
func SectionHeader(palette style.Palette, title string, width int) string {
	rule := strings.Repeat(style.SectionSeparator, max(0, width-ansi.StringWidth(title)-1))

	return palette.Bold(style.FgBase, title+" ") + palette.Fg(style.Separator, rule)
}

// KeyValue is a detail line: the key dim in a column of keyWidth cells, then the value.
func KeyValue(palette style.Palette, key, value string, keyWidth int) string {
	return palette.Fg(style.FgMoreSubtle, PadRight(key, keyWidth)) + " " + palette.Fg(style.FgBase, value)
}

// PadRight is s padded with spaces to width cells; a longer s stays.
func PadRight(s string, width int) string {
	return s + strings.Repeat(" ", max(0, width-ansi.StringWidth(s)))
}

// PadLeft is s right aligned in width cells.
func PadLeft(s string, width int) string {
	return strings.Repeat(" ", max(0, width-ansi.StringWidth(s))) + s
}

// Cut is s cut to width cells with an ellipsis.
func Cut(s string, width int) string { return ansi.Truncate(s, max(width, 0), style.Ellipsis) }

// ValueLine is a label on the left and a value on the right edge of width cells, the gap filled with dim dots.
func ValueLine(palette style.Palette, label, value string, width int, color style.Token) string {
	value = ansi.Truncate(value, max(width-BorderCells, 0), style.Ellipsis)
	label = ansi.Truncate(label, max(width-ansi.StringWidth(value)-BorderCells, 0), style.Ellipsis)
	dots := max(width-ansi.StringWidth(label)-ansi.StringWidth(value)-1, 0)

	return palette.Fg(style.FgMoreSubtle, label) + " " +
		palette.Fg(style.Separator, strings.Repeat(style.DetailSeparator, dots)) + palette.Fg(color, value)
}

// Pane is the scrolling window of an overlay page drawn as prepared lines, shared by the overlays that lay their pages
// out themselves (checkpoints, agents, quota).
type Pane struct {
	offset, rows, total int
	follow              bool
}

// Fit sets the page to total lines in an overlay of height rows and returns how many of them show.
func (p *Pane) Fit(total, height int) int {
	p.total, p.rows = total, FitView(total, height)

	return p.rows
}

// Scroll moves the content by delta rows, within the page.
func (p *Pane) Scroll(delta int) {
	p.follow = false
	p.offset = min(max(p.offset+delta, 0), max(0, p.total-p.rows))
}

// Page scrolls by whole pages, keeping one row of the last page in view.
func (p *Pane) Page(pages int) { p.Scroll(pages * max(1, p.rows-1)) }

// Top jumps to the first row.
func (p *Pane) Top() { p.Scroll(-p.total) }

// Bottom jumps to the last row.
func (p *Pane) Bottom() { p.Scroll(p.total) }

// Rewind goes back to the first row without following a cursor, for a page that just changed.
func (p *Pane) Rewind() { p.offset = 0 }

// Jump shows line at the top, without following a cursor.
func (p *Pane) Jump(line int) { p.offset, p.follow = line, false }

// Restart goes back to the first row and follows the cursor, for a freshly opened page.
func (p *Pane) Restart() { p.offset, p.follow = 0, true }

// Follow makes the next Reveal scroll the focused item into view; a cursor move calls it.
func (p *Pane) Follow() { p.follow = true }

// Offset is the first line shown.
func (p *Pane) Offset() int { return p.offset }

// Rows is how many lines show, as of the last Fit.
func (p *Pane) Rows() int { return p.rows }

// Total is the page's length, as of the last Fit.
func (p *Pane) Total() int { return p.total }

// Reveal scrolls the line of the focused item into view when a cursor move asked for it; itemLine is the line of each
// item and focused -1 is none.
func (p *Pane) Reveal(itemLine []int, focused int) {
	if p.follow && focused >= 0 && focused < len(itemLine) {
		line := itemLine[focused]

		switch {
		case line < p.offset:
			p.offset = line
		case line >= p.offset+p.rows:
			p.offset = line - p.rows + 1
		default:
		}
	}

	p.Scroll(0)
	p.follow = false
}

// Visible is the window of lines, each gutter cells in and text cells wide, with the scrollbar column on the right when
// the page overflows.
func (p *Pane) Visible(palette style.Palette, lines []string, text, gutter int) []string {
	bar := style.Scrollbar{Total: p.total, View: p.rows, Offset: p.offset}.Cells(palette, false)
	parts := make([]string, 0, p.rows)

	for i := range p.rows {
		row := ""
		if p.offset+i < len(lines) {
			row = lines[p.offset+i]
		}

		cell := " "
		if bar != nil {
			cell = bar[i]
		}

		parts = append(parts, strings.Repeat(" ", gutter)+style.Scrollbar{}.Append(row, text, cell))
	}

	return parts
}

// Hits names the item rows in view, so a click can tell which it landed on; rowAt holds each line's [ItemID].
func (p *Pane) Hits(rowAt []string) *ListHit {
	from, to := p.offset, min(len(rowAt), p.offset+p.rows)
	if len(rowAt) == 0 || to <= from {
		return nil
	}

	return &ListHit{Top: FrameTop, Rows: slices.Clone(rowAt[from:to]), Selected: -1}
}

// ItemID is the mouse target of the item at that index of a [Pane]'s page, "" for a line that holds none.
func ItemID(item int) string {
	if item < 0 {
		return ""
	}

	return strconv.Itoa(item)
}

// permissionTitle is the selector title crush's permission gate asks with, "Allow bash? git push (rule bash git *)".
var permissionTitle = regexp.MustCompile(`(?s)^Allow (\S+)\? (.*) \(rule (.*)\)$`)

// permission redraws an approval selector of crush's permission gate as Crush's permission dialog: a "Permission
// Required" title and the tool, subject and rule as labelled rows above the choices.
func permission(palette style.Palette, p picker) picker {
	m := permissionTitle.FindStringSubmatch(p.title)
	if m == nil {
		return p
	}

	label := func(name, value string) string { // a newline would break the row; it shows as ^J, as the gate writes it
		return " " + palette.Fg(style.FgSubtle, name) + "  " + palette.Fg(style.FgBase, strings.ReplaceAll(value, "\n", "^J"))
	}

	p.title = "Permission Required"
	p.heading = append([]string{label("Tool   ", m[1]), label("Subject", m[2]), label("Rule   ", m[3]), ""}, p.heading...)
	p.hints = []Hint{HintChoose, {KeyEnter, "answer"}, {keyEsc, "deny"}}

	return p
}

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
			Title: strings.Repeat("  ", item.Depth) + item.Label, Note: mark(item), Info: providerLast(item.Detail),
			Swatch: m.Swatches[item.ID], Match: Matches(item.Label, sel.Query),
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
		node: id, ids: ids, title: sel.Title, info: radios(palette, sel.Tabs, sel.Tab), heading: notes(palette, sel),
		searchable: sel.Searchable, query: sel.Query, rows: list, selected: selected, loading: sel.Loading,
		hints: hints,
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
		node: id, ids: ids, title: "Settings", searchable: set.Searchable, query: set.Query, rows: list,
		selected: selected, hints: []Hint{HintChoose, {KeyEnter, "change"}, HintClose},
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
		limit = max(1, min(MaxHeight, area.Rows-BorderCells))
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
		Title: p.title, TitleInfo: p.info, Parts: []string{strings.Join(parts, "\n")},
		Help: HelpLine(palette, p.hints, inner),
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
		Node: p.node, Top: top, Items: ids, Selected: p.selected, Rows: ids[offset:min(len(ids), offset+height)],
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

// Prompt is a dialog that asks for one line of text, such as a session's new name.
type Prompt struct {
	Title string
	Input Input
	Hints []Hint
}

// Prompt draws p in the shared dialog frame, centred in area.
func (m *Modal) Prompt(palette style.Palette, id string, p Prompt, area Area) Block {
	if m.id != id {
		m.id, m.scroll = id, Scroll{}
	}

	width := max(0, min(MaxWidth, area.W))
	inner := max(0, width-BorderCells)
	row := " " + palette.Fg(style.Primary, ">") + " " + p.Input.view(palette, max(0, inner-promptCells))
	lines := Render(palette, width, Frame{
		Title: p.Title, Parts: []string{"", row, ""}, Help: HelpLine(palette, p.Hints, inner),
	})

	x, y := Place("", area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y}
}

// Row is one list entry.
type Row struct {
	Title, Info string
	Modified    bool
	// Header marks a noninteractive section label.
	Header bool
	// InfoTag is a dim marker inserted after the first word of Info when it fits, or after a one-word Info.
	InfoTag string
	// Tag is dim text after the title, such as the owner of a setting.
	Tag, Note string
	// Match are the rune indexes of Title the filter matched.
	Match []int
	// Swatch is a run of coloured blocks (style.Swatch) of SwatchCells cells, drawn after Info; the author-like Info is
	// cut first when the column is narrow, and the swatch is dropped when it cannot fit at all.
	Swatch string
	// Pin, when not PinNone, reserves a star column before the title: filled when pinned, hollow and dim on the
	// selected or hovered row only, so unpinned rows stay clean.
	Pin Pin
	// Hover marks the row under the pointer.
	Hover bool
	// Edit, when set, replaces Info with a text input and paints the row in the primary colour.
	Edit *Input
}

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

// star is the lead of the title for the state: a filled star in the warning colour, a hollow dim one when lit, blanks
// otherwise.
func (r Row) star(palette style.Palette, state rowState) string {
	lit := state == focused || r.Hover

	switch {
	case r.Pin == PinNone:
		return ""
	case r.Pin == PinOn && state == focused:
		return style.StarOn + " "
	case r.Pin == PinOn:
		return palette.Fg(style.Warning, style.StarOn) + " "
	case lit && state == focused:
		return style.StarOff + " "
	case lit:
		return palette.Fg(style.FgMostSubtle, style.StarOff) + " "
	default:
		return strings.Repeat(" ", PinCells)
	}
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
	if r.Header {
		title := ansi.Truncate(r.Title, max(0, width-padCells-1), style.Ellipsis)

		return " " + SectionHeader(palette, title, max(0, width-padCells)) + " "
	}

	if r.Edit != nil {
		return r.paintEdit(palette, width)
	}

	title, info := underline(r.Title, r.Match), r.Info
	info = r.taggedInfo(palette, info, width, state)
	info = r.withSwatch(info, width)
	tag, note := r.Tag, r.Note

	if state != focused {
		title, info = r.base(palette, title), r.subtle(palette, info)
		tag, note = palette.Fg(style.FgMostSubtle, tag), r.subtle(palette, note)
	}

	if tag != "" {
		title += " " + tag
	}

	title = r.star(palette, state) + title

	info = joinNote(note, info)

	if r.Modified {
		marker := r.subtle(palette, " *")
		_, cutInfo, _ := split("", info, width)
		room := max(0, width-padCells-ansi.StringWidth(cutInfo)-ansi.StringWidth(" *"))
		title = ansi.Truncate(title, room, style.Ellipsis) + marker
	}

	title, info, gap := split(title, info, width)

	if state == focused {
		return palette.Fill(style.Primary, style.OnPrimary, " "+title+strings.Repeat(" ", gap)+info+" ")
	}

	return " " + title + strings.Repeat(" ", gap) + info + " "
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
	case ansi.Strip(note) == style.Check:
		return note + " " + info
	default:
		return note + " " + style.DetailSeparator + " " + info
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
			_, _ = out.WriteString("\x1b[4m" + string(r) + "\x1b[24m") // writes to a [strings.Builder] cannot fail

			continue
		}

		_, _ = out.WriteRune(r) // writes to a [strings.Builder] cannot fail
	}

	return out.String()
}

// Matches returns the rune indexes of text that spell query as a case-insensitive subsequence, or nil when it does not.
func Matches(text, query string) []int {
	if query == "" {
		return nil
	}

	_, match, _ := Fuzzy(text, query)

	return match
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

// List paints the rows in a window of height rows at offset, with a scrollbar column when they overflow.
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

// Tabs is a dialog of tabs over a list the frontend owns.
type Tabs struct {
	Title    string
	Names    []string
	Current  int
	Rows     []Row
	Selected int
	// Filter is the filter row, nil for none.
	Filter *Input
	Status string // a line under the tabs, such as a validation error; "" for none
	// Note is a dim line under the tabs while there is no Status, such as the help of the picked row; "" for none.
	Note string
	// OnTabs gives the keys to the tab strip: the open tab is filled and the rows recede with no selected row.
	OnTabs bool
	Hints  []Hint
}

// Tabs draws t as Crush's picker dialog with a tab strip under the title, centred in area.
func (m *Modal) Tabs(palette style.Palette, id string, t Tabs, area Area) Block {
	ids := make([]string, len(t.Rows))
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}

	width := max(0, min(MaxWidth, area.W)-BorderCells)
	strip, spans := tabStripWindow(palette, t.Names, t.Current, t.OnTabs, width, m.TabHover)
	heading := []string{strip}

	var below []string

	switch {
	case t.Status != "":
		below = noteLines(palette, style.Warning, t.Status, width)
	case t.Note != "":
		below = noteLines(palette, style.FgMostSubtle, t.Note, width)
	default:
	}

	query := ""
	m.Query = t.Filter

	if t.Filter != nil {
		query = t.Filter.Text
	}

	block := m.picker(palette, id, picker{
		ids: ids, title: t.Title, heading: heading, searchable: t.Filter != nil, query: query, rows: t.Rows,
		selected: t.Selected, hints: t.Hints, dim: t.OnTabs, settings: true, below: below,
	}, area)

	// The strip follows the top border, the title and a blank row, then the filter row and a blank row when there is
	// one.
	block.TabRow = FrameTop
	if t.Title == "" {
		block.TabRow--
	}

	if t.Filter != nil {
		block.TabRow += 2
	}

	for i := range spans {
		if spans[i][1] > spans[i][0] {
			spans[i][0]++ // the left border
			spans[i][1]++
		}
	}

	block.Tabs = spans

	return block
}

// tabStripWindow keeps complete labels around the active tab and returns their painted cell spans.
func tabStripWindow( //nolint:cyclop,funlen,gocognit // window selection and painting must share the same cell positions
	palette style.Palette, names []string, current int, focused bool, width int, hover string,
) (string, [][2]int) {
	spans := make([][2]int, len(names))
	if len(names) == 0 || width <= 0 {
		return "", spans
	}

	current = min(max(current, 0), len(names)-1)
	start, end := current, current+1

	cost := func(a, b int) int {
		n := 1
		if a > 0 {
			n += 2
		}

		if b < len(names) {
			n += 2
		}

		for i := a; i < b; i++ {
			n += ansi.StringWidth(names[i]) + len("   ")
		}

		return n
	}
	for {
		if start > 0 && cost(start-1, end) <= width {
			start--

			continue
		}

		if end < len(names) && cost(start, end+1) <= width {
			end++

			continue
		}

		break
	}

	var out strings.Builder

	column := 0
	write := func(text string) { _, _ = out.WriteString(text); column += ansi.StringWidth(text) }
	write(" ")

	control := func(label string, index int) {
		if column+2 > width {
			return
		}

		begin := column

		text := label
		if hover == strconv.Itoa(index) {
			text = palette.FgHover(style.FgSubtle, text)
		} else {
			text = palette.Fg(style.FgSubtle, text)
		}

		write(text)

		spans[index] = [2]int{begin, column}

		write(" ")
	}
	if start > 0 {
		control(style.PreviousMarker, start-1)
	}

	for i := start; i < end; i++ {
		reserve := 0
		if end < len(names) {
			reserve = 2
		}

		available := max(0, width-column-reserve)
		label := ansi.Truncate(" "+names[i]+" ", available, style.Ellipsis)
		begin := column

		switch {
		case i == current && focused:
			label = palette.Fill(style.Primary, style.OnPrimary, label)
		case i == current:
			label = "\x1b[4m" + palette.Fg(style.Primary, label) + "\x1b[24m"
		case hover == strconv.Itoa(i):
			label = palette.FgHover(style.FgSubtle, label)
		default:
			label = palette.Fg(style.FgSubtle, label)
		}

		write(label)

		spans[i] = [2]int{begin, column}
		if column < width-reserve {
			write(" ")
		}
	}

	if end < len(names) {
		control(style.FocusMarker, end)
	}

	return out.String(), spans
}

// noteLines wraps a status or help line to width cells, one cell in from the border on every row.
func noteLines(palette style.Palette, token style.Token, text string, width int) []string {
	rows := Wrap(palette, token, text, max(width-1, 1))

	for i := range rows {
		rows[i] = " " + rows[i]
	}

	return rows
}

// Wrap lays s out at word boundaries, at most width cells per row, painted in token.
func Wrap(palette style.Palette, token style.Token, s string, width int) []string {
	rows := strings.Split(ansi.Wrap(strings.TrimSpace(s), max(width, 1), ""), "\n")

	for i, row := range rows {
		rows[i] = palette.Fg(token, row)
	}

	return rows
}
