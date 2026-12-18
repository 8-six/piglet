// Package dialog draws Crush's dialog chrome: a rounded frame in the theme's primary colour, a title with a diagonal
// fill, list rows and a help line, for PiG's selector, settings and overlay nodes.
package dialog

import (
	"cmp"
	"math"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/hints"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/states"
	"github.com/8-six/truffle/frontend/style"
	"github.com/8-six/truffle/frontend/truncate"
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

	width := frameWidth(area)
	inner := max(0, width-BorderCells)
	text := Wrap(palette, style.FgBase, c.Text, max(1, inner-padCells))

	for i := range text {
		text[i] = " " + text[i]
	}

	parts := append([]string{""}, text...)
	parts = append(parts, "")

	confirmKey := ""
	if len(c.Hints) > 0 {
		confirmKey = c.Hints[0].Key
	}

	lines := Render(palette, width, Frame{
		Title: c.Title, TitleToken: style.Error, Parts: parts,
		Help: helpLineWithKey(palette, c.Hints, inner, confirmKey, style.Error),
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
	MaxWidth = 76
	// MaxHeight is the tallest standard dialog, border included.
	MaxHeight = 20

	// BorderCells is the cells the frame's border takes across or down: one on each side.
	BorderCells = 2

	frameInset = 4 // cells a dialog keeps free on both sides of its area

	halves   = 2 // centring divides the free room by this
	padCells = 2 // one cell of padding on each side of a title, row or help line
)

// Area is the column dialogs draw in: its left cell X, its width W, and the terminal rows Rows they centre against.
type Area struct {
	X, W, Rows int
}

// Frame is the content of one dialog; every part is already painted and no wider than the inner width.
type Frame struct {
	Title      string
	TitleToken style.Token // title colour; Primary when empty
	// Meta sits right-aligned in the title row after the diagonal hatch, such as scroll percent or progress.
	Meta string
	// TitleInfo is the older name for Meta, kept for callers not yet moved.
	TitleInfo string
	Parts     []string
	Help      string
}

// TitleLine is the title, a space and the diagonal fill up to width cells, the fill running from primary to secondary.
func TitleLine(palette style.Palette, title string, width int) string {
	return titleLineWithToken(palette, title, width, style.Primary)
}

func titleLineWithToken(palette style.Palette, title string, width int, token style.Token) string {
	if ansi.StringWidth(title) > width {
		return ansi.Truncate(title, width, style.Ellipsis)
	}

	fill := width - ansi.StringWidth(title) - 1
	if fill <= 0 || style.PiTouch {
		return title
	}

	return title + " " + palette.Gradient(token, style.Secondary, strings.Repeat(style.Diagonal, fill))
}

// Render draws f in a frame width cells wide, border included, and returns its rows.
//
//nolint:cyclop,gocognit // one branch per case it draws
func Render(palette style.Palette, width int, f Frame) []string {
	inner := max(0, width-BorderCells)

	var body []string

	inTitle := f.Title != "" && !style.Mix // the mixed look puts the title in the top border

	if inTitle {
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
		if n := len(body); n > 0 && strings.TrimSpace(ansi.Strip(body[n-1])) != "" {
			body = append(body, "")
		}

		body = append(body, f.Help)
	}

	if style.Mix {
		return mixFrame(palette, f, body, inner)
	}

	if style.PiTouch {
		// Pi frames a selector with rules in the border colour above and below it, and no sides.
		rule := palette.Rule(style.Border, width)
		out := make([]string, 0, len(body)+BorderCells)
		out = append(out, rule)

		for _, row := range body {
			out = append(out, " "+PadTo(row, inner)+" ")
		}

		return append(out, rule)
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
	meta := f.Meta

	if meta == "" {
		meta = f.TitleInfo
	}

	if meta != "" && ansi.StringWidth(f.Title)+2+ansi.StringWidth(meta) > room {
		meta = ""
	}

	token := f.TitleToken
	if token == "" {
		token = style.Primary
	}

	title := palette.Fg(token, f.Title)

	// The meta keeps one blank cell between itself and the hatch, so "╱╱╱42%" never runs together.
	gap := 0
	if meta != "" {
		gap = 1
	}

	fill := max(0, room-ansi.StringWidth(meta)-gap)
	line := titleLineWithToken(palette, title, fill, token)

	if meta != "" {
		line = PadTo(line, fill) + strings.Repeat(" ", gap) + meta
	}

	return " " + PadTo(line, room) + " "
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
	// Source maps each body row of an extension overlay to the row of the component's own lines it came from, when
	// Fit wrapped some of them; nil when every row is the component's own.
	Source []int
	// Docked marks a block that takes the editor's place rather than floating over the chat.
	Docked bool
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

	viewerShare = 80 // percent of the screen a viewer takes
	percent     = 100
)

// FrameTop is the rows above a titled frame's body: the top border, the title and a blank row; in the mixed look the
// title sits in the top border, so only it and the blank row.
var FrameTop = map[bool]int{false: 3, true: 2}[style.Mix] //nolint:gochecknoglobals,mnd // prototype switch

// viewerChrome is the rows around a viewer's body: the frame's top, then the help line and bottom border.
var viewerChrome = FrameTop + 2 //nolint:gochecknoglobals // follows FrameTop

// Size is a viewer overlay's width and height in area: 80% of it, at most MaxViewerWidth wide and never wider than the
// area's column.
func Size(area Area) (width, height int) {
	width = frameWidth(area)
	height = max(min(area.Rows, viewerChrome+1), area.Rows*viewerShare/percent)

	return width, height
}

// frameWidth is the shared overlay width: min(76, pane-4) cells, border included, never negative.
func frameWidth(area Area) int { return max(0, min(MaxWidth, area.W-frameInset)) }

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

// HelpLine is the one footer builder of every overlay: it hands the hint bindings to bubbles' help.Model, keeping
// esc close/back visible first when the row is narrow, with one cell of padding on the left.
func HelpLine(palette style.Palette, list []Hint, width int) string {
	return helpLineWithKey(palette, list, width, "", "")
}

// helpLineWithKey is HelpLine with an optional key painted in token, used by the destructive confirm's yes key.
func helpLineWithKey(palette style.Palette, list []Hint, width int, key string, token style.Token) string {
	items := make([]hints.Item, len(list))

	for i, hint := range list {
		items[i] = hints.Item{Key: hint.Key, Desc: hint.Desc}
	}

	kept := hints.Fit(items, max(0, width-padCells), true)
	keyTokens := make([]style.Token, len(kept))

	for i, hint := range kept {
		if key != "" && hint.Key == key {
			keyTokens[i] = token
		}
	}

	return " " + hints.RenderTokens(palette, kept, keyTokens)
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
			_, _ = out.WriteString(style.Reverse(cell)) // writes to a [strings.Builder] cannot fail
		case i >= from && i < to:
			// Writes to a [strings.Builder] cannot fail.
			_, _ = out.WriteString(palette.Fill(style.SelBg, style.SelFg, cell))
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

	width := min(frameWidth(area), max(o.Width, widest(o.Lines))+BorderCells)
	lines, source := framed(palette, o.Lines, width)
	x, y := Place(o.Anchor, area, width, len(lines))

	return Block{Lines: lines, X: x, Y: y, Source: source}
}

// Docked draws an extension's component that takes the editor's place, framed at the editor's full width rather
// than the standard dialog's MaxWidth, so it spans the column the composer spans. Its top-left is the dock's.
func Docked(palette style.Palette, o fe.Overlay, width int) Block {
	width = max(BorderCells, width)
	lines, source := framed(palette, o.Lines, width)

	return Block{Lines: lines, Source: source}
}

// framed puts an extension's lines in a frame width cells wide. In the mix look a component that opens on a short
// title over a blank row has that title lifted into the top border, as Truffle's own dialogs draw theirs, and source
// still maps each body row back to the component's row, so a click lands where the component drew it.
func framed(palette style.Palette, lines []string, width int) ([]string, []int) {
	title, body, lifted := liftTitle(lines)
	parts, source := Fit(body, width-BorderCells)

	if !lifted {
		return Render(palette, width, Frame{Parts: parts}), source
	}

	shifted := make([]int, 0, len(parts)+1)
	shifted = append(shifted, 1) // the blank row under the border stands for the component's own blank row

	for i := range parts {
		row := i
		if source != nil {
			row = source[i]
		}

		shifted = append(shifted, row+liftedRows)
	}

	return Render(palette, width, Frame{Title: title, Parts: parts}), shifted
}

// LiftedTitle is the title Docked lifts into a component's top border, if it lifts one.
func LiftedTitle(lines []string) (string, bool) {
	title, _, ok := liftTitle(lines)

	return title, ok
}

// liftedRows is the title row and the blank row under it that liftTitle takes from a component.
const liftedRows = 2

// maxLiftedTitle is the widest first row liftTitle reads as a title rather than content.
const maxLiftedTitle = 24

func liftTitle(lines []string) (title string, body []string, lifted bool) {
	if !style.Mix || len(lines) < liftedRows {
		return "", lines, false
	}

	head := strings.TrimSpace(ansi.Strip(lines[0]))
	if head == "" || ansi.StringWidth(head) > maxLiftedTitle || strings.TrimSpace(ansi.Strip(lines[1])) != "" {
		return "", lines, false
	}

	return head, lines[liftedRows:], true
}

// Fit fits an extension component's lines into a frame room cells wide. PiG renders a component's lines at a width
// it works out from the terminal, which is wider than the room the sidebar leaves, so a row that does not fit would
// lose its end. When any row is too wide, every row keeps one blank cell before the border, a title row's rule of
// diagonals is cut short, and any other row wraps under its own indent. source maps each row to the component's row
// it came from, so a click still lands where the component drew it; it is nil when nothing had to change.
func Fit(lines []string, room int) (fitted []string, source []int) {
	if room < 1 || widest(lines) <= room {
		return lines, nil
	}

	room = max(1, room-1)

	for i, line := range lines {
		plain := strings.TrimRight(ansi.Strip(line), " ")

		switch {
		case ansi.StringWidth(plain) <= room:
			fitted, source = append(fitted, ansi.Truncate(line, room, "")), append(source, i)
		case strings.HasSuffix(plain, style.Diagonal):
			fitted, source = append(fitted, ansi.Truncate(line, room, "")), append(source, i)
		default:
			indent := len(plain) - len(strings.TrimLeft(plain, " "))
			lead := strings.Repeat(" ", indent)
			body := ansi.TruncateLeft(line, indent, "")

			for row := range strings.SplitSeq(ansi.Wrap(body, max(1, room-indent), " "), "\n") {
				fitted, source = append(fitted, lead+strings.TrimRight(row, " ")), append(source, i)
			}
		}
	}

	return fitted, source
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
		plain := ansi.Strip(row)
		if plain == "" {
			return palette.Fill(style.SelBg, style.SelFg, style.ListCursor)
		}

		return palette.Fill(style.SelBg, style.SelFg, style.ListCursor+plain[1:])
	}

	if hovered {
		return palette.FgHover(style.FgBase, ansi.Strip(row))
	}

	return row
}

// SectionHeader is "Title ─────" to width.
func SectionHeader(palette style.Palette, title string, width int) string {
	rule := strings.Repeat(style.SectionSeparator, max(0, width-ansi.StringWidth(title)-1))

	return palette.Bold(style.TextMuted, title+" ") + palette.Fg(style.Separator, rule)
}

// KeyValue is a detail line: the key dim in a column of keyWidth cells, then the value.
func KeyValue(palette style.Palette, key, value string, keyWidth int) string {
	return palette.Fg(style.TextMuted, PadRight(key, keyWidth)) + " " + palette.Fg(style.Text, value)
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
func Cut(s string, width int) string { return truncate.End(s, width) }

// leaderCells is the least room a dot leader takes between a label and its value: a space, a dot and a space.
const leaderCells = 3

// ValueLines lays a label and value in width cells. When the value fits, the label sits on the left, the value on the
// right edge, and dim dots fill the gap. When it does not, the row wraps under the label: the first word(s) after the
// label and dots and the rest on full-width lines below its left edge. Every line is at most width cells.
func ValueLines(palette style.Palette, label, value string, width int, color style.Token) []string {
	if width <= 0 {
		return nil
	}

	labelWidth := ansi.StringWidth(label)
	valueWidth := ansi.StringWidth(value)

	// A space on both sides of the dots keeps the leader from running into the label or the value.
	if labelWidth+leaderCells+valueWidth <= width {
		dots := max(width-labelWidth-valueWidth-len("  "), 1) // the space on each side of the dots

		return []string{palette.Fg(style.FgMoreSubtle, label) + " " +
			palette.Fg(style.Separator, strings.Repeat(style.DetailSeparator, dots)) + " " + palette.Fg(color, value)}
	}

	const firstLeader = leaderCells // a space after the label, at least one dot and a space

	firstWidth := width - labelWidth - firstLeader

	head, rest := splitFirstWord(value, firstWidth)
	if firstWidth < 1 || head == "" {
		label = ansi.Truncate(label, width, style.Ellipsis)
		lines := []string{palette.Fg(style.FgMoreSubtle, label)}

		for line := range strings.SplitSeq(ansi.Wrap(value, width, ""), "\n") {
			lines = append(lines, palette.Fg(color, line))
		}

		return lines
	}

	dots := max(width-labelWidth-2-ansi.StringWidth(head), 1)
	lines := []string{palette.Fg(style.FgMoreSubtle, label) + " " +
		palette.Fg(style.Separator, strings.Repeat(style.DetailSeparator, dots)) + " " + palette.Fg(color, head)}

	if rest != "" {
		for line := range strings.SplitSeq(ansi.Wrap(rest, width, ""), "\n") {
			lines = append(lines, palette.Fg(color, line))
		}
	}

	return lines
}

// splitFirstWord takes the longest leading words of value that fit in width cells and returns the rest.
func splitFirstWord(value string, width int) (head, rest string) {
	words := strings.Fields(value)

	used := 0
	n := 0

	for i, word := range words {
		need := ansi.StringWidth(word)
		if i > 0 {
			need++
		}

		if used+need > width {
			break
		}

		used += need
		n = i + 1
	}

	return strings.Join(words[:n], " "), strings.Join(words[n:], " ")
}

// Pane is the scrolling window of an overlay page drawn as prepared lines, shared by the overlays that lay their pages
// out themselves (agents, quota).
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

// permissionTitle is the selector title the pig-agents gate asks with, "Allow bash? git push (rule bash git *)".
var permissionTitle = regexp.MustCompile(`(?s)^Allow (\S+)\? (.*) \(rule (.*)\)$`)

// mixChoices are the permission gate's choices as Claude Code words them.
//
//nolint:gochecknoglobals // fixed labels
var mixChoices = map[string]string{
	"Allow":                  "Yes",
	"Allow for this session": "Yes, and don't ask again this session",
	"Deny":                   "No",
	"Deny with a reason":     "No, and tell the agent what to do instead",
}

// maxNumbered is the most choices a numbered selector has: one digit key each.
const maxNumbered = 9

// Numbered reports whether the selector's choices are numbered and answered with a digit key, as Claude Code's
// prompts are: in the mixed look, for a short list with no filter.
func Numbered(sel fe.Selector) bool {
	return style.Mix && !sel.Searchable && sel.Confirm == "" && len(sel.Tabs) < minTabs &&
		len(sel.Items) > 1 && len(sel.Items) <= maxNumbered
}

// mixPermission is the permission prompt as Claude Code draws it: the kind of call as the title, what it runs and the
// rule that asked under it, then "Do you want to proceed?" over the numbered choices.
func mixPermission(palette style.Palette, p picker, tool, subject, rule string) picker {
	p.title = permissionKind(tool)
	p.heading = append([]string{
		"  " + palette.Fg(style.FgBase, strings.ReplaceAll(subject, "\n", "^J")),
		"  " + palette.Fg(style.FgSubtle, "rule "+rule),
		"",
		" " + palette.Fg(style.FgBase, "Do you want to proceed?"),
	}, p.heading...)
	p.hints = []Hint{{"1-" + strconv.Itoa(len(p.rows)), hintAnswer}, HintChoose, {KeyEnter, hintSelect}, {keyEsc, "no"}}

	return p
}

// permissionKind is the prompt's title for a tool: "Bash command", "Edit file", or "Agent call" for any other.
func permissionKind(tool string) string {
	switch tool {
	case toolBash:
		return "Bash command"
	case "edit", "multiedit":
		return "Edit file"
	case "write":
		return "Write file"
	case "read":
		return "Read file"
	default:
		return strings.ToUpper(tool[:1]) + tool[1:] + " call"
	}
}

// permission redraws an approval selector of pig-agents' permission gate as Crush's permission dialog: a "Permission
// Required" title and the tool, subject and rule as labelled rows above the choices.
func permission(palette style.Palette, p picker) picker {
	m := permissionTitle.FindStringSubmatch(p.title)
	if m == nil {
		return p
	}

	label := func(name, value string) string { // a newline would break the row; it shows as ^J, as the gate writes it
		return " " + palette.Fg(style.FgSubtle, name) + "  " + palette.Fg(style.FgBase, strings.ReplaceAll(value, "\n", "^J"))
	}

	if style.Mix {
		return mixPermission(palette, p, m[1], m[2], m[3])
	}

	p.title = "Permission Required"
	p.heading = append([]string{label("Tool   ", m[1]), label("Subject", m[2]), label("Rule   ", m[3]), ""}, p.heading...)
	p.hints = []Hint{HintChoose, {KeyEnter, hintAnswer}, {keyEsc, "deny"}}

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
	if sel.Confirm != "" {
		return m.confirmSelector(palette, id, sel, area)
	}

	list := make([]Row, 0, len(sel.Items))
	ids := make([]string, 0, len(sel.Items))

	numbered := Numbered(sel)
	asks := style.Mix && permissionTitle.MatchString(sel.Title)

	for i, item := range sel.Items {
		label := item.Label
		if asks {
			label = cmp.Or(mixChoices[label], label)
		}

		if numbered {
			label = strconv.Itoa(i+1) + ". " + label
		}

		list = append(list, Row{
			Title: strings.Repeat("  ", item.Depth) + label, Note: mark(item), Info: providerLast(item.Detail),
			Swatch: m.Swatches[item.ID], Match: Matches(item.Label, sel.Query),
		})
		ids = append(ids, item.ID)
	}

	selected := slices.IndexFunc(sel.Items, func(item fe.SelectorItem) bool { return item.ID == sel.Selected })

	helpHints := []Hint{HintChoose, {KeyEnter, hintSelect}}
	if numbered {
		helpHints = []Hint{{"1-" + strconv.Itoa(len(sel.Items)), "pick"}, HintChoose, {KeyEnter, hintSelect}}
	}

	if len(sel.Tabs) >= minTabs {
		helpHints = append(helpHints, Hint{"tab", "switch"})
	}

	helpHints = append(helpHints, HintClose)

	return m.picker(palette, id, permission(palette, picker{
		node: id, ids: ids, title: sel.Title, info: radios(palette, sel.Tabs, sel.Tab), heading: notes(palette, sel),
		searchable: sel.Searchable, query: sel.Query, rows: list, selected: selected, loading: sel.Loading,
		hints: helpHints,
	}), area)
}

// confirmSelector draws PiG's yes/no confirm selector through the one confirm dialog: destructive title, y confirm key
// in Error and n cancel, matching the session delete confirmation.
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

	return m.Confirm(palette, id, Confirm{
		Title: title, Text: strings.Join(parts, "\n\n"),
		Hints: []Hint{{Key: "y", Desc: "confirm"}, {Key: "n", Desc: "cancel"}},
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

	width := frameWidth(area)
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
		parts = append(parts, " "+states.Loading(palette, style.Spinner, "Loading"))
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

		return prompt + style.Reverse(" ") + hint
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

	width := frameWidth(area)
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
	// Current marks the active or current item: a ● indicator replaces the leading space, or follows ▸ when selected.
	Current bool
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

	// dotColumn reserves the current-row dot's column on a row that is not current, so titles stay in line; List sets
	// it when any of its rows is current.
	dotColumn bool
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
	if r.Header && r.Title == "" { // a blank row between sections
		return strings.Repeat(" ", width)
	}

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

	lead := r.lead(palette, state)

	title, info, gap := split(title, info, max(0, width-ansi.StringWidth(lead)+1))

	if state == focused {
		return palette.Fill(style.SelBg, style.SelFg, lead+title+strings.Repeat(" ", gap)+info+" ")
	}

	return lead + title + strings.Repeat(" ", gap) + info + " "
}

// RowGutter is the cells before a row's title: one of padding, the cursor column and a space. The title starts in
// the same column as the filter's text after its " > " prompt, and the cursor sits under the frame's title.
const RowGutter = 3

// lead is the gutter before the title. It is the same width on every row of a list, focused or not, so the focus
// never shifts a title sideways; a list with a current row gives every row a dot column, filled on the current one.
func (r Row) lead(palette style.Palette, state rowState) string {
	cursor := " "
	if state == focused {
		cursor = style.ListCursor
	}

	lead := " " + cursor + " "

	switch {
	case r.Current && state == focused:
		lead += style.StatusDot + " "
	case r.Current:
		lead += palette.Fg(style.Primary, style.StatusDot) + " "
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
	// OnTabs gives the keys to the tab strip: the open tab is focused and the rows recede with no selected row.
	OnTabs bool
	// Done marks tabs already completed, such as answered ask questions; they carry a ✓ prefix.
	Done  map[int]bool
	Hints []Hint
}

// Tabs draws t as Crush's picker dialog with a tab strip under the title, centred in area.
func (m *Modal) Tabs(palette style.Palette, id string, t Tabs, area Area) Block {
	ids := make([]string, len(t.Rows))
	for i := range ids {
		ids[i] = strconv.Itoa(i)
	}

	width := max(0, frameWidth(area)-BorderCells)
	strip, spans := TabStrip(palette, t.Names, t.Current, t.Done, t.OnTabs, width, m.TabHover)
	heading := []string{strip}

	statusToken := style.FgMostSubtle
	description := t.Note

	if t.Status != "" {
		statusToken, description = style.Warning, t.Status
	}

	below := descriptionBox(palette, description, width, statusToken)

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

// TabStrip is Crush's one tab component: the active tab is Accent and underlined, done tabs carry a ✓ prefix,
// overflow shows ‹ or ›, and complete labels stay around the active tab. It returns the painted line and each tab's
// cell span.
func TabStrip( //nolint:cyclop,funlen,gocognit // window selection and painting must share the same cell positions
	palette style.Palette, names []string, current int, done map[int]bool, _ bool, width int, hover string,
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
		text := " " + names[i] + " "

		if done[i] {
			text = " " + style.Check + " " + names[i] + " "
		}

		label := ansi.Truncate(text, available, style.Ellipsis)
		begin := column

		switch {
		case i == current:
			label = style.Underline(palette.Bold(style.Accent, label))
		case hover == strconv.Itoa(i):
			label = palette.FgHover(style.Text, label)
		default:
			label = palette.Fg(style.TextMuted, label)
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

// DescriptionLines is the fixed height of a settings description area.
const DescriptionLines = 3

// descriptionBox is the fixed three-line description under a settings list, separated from it by a rule. Text wraps
// under its label, preserving its beginning, and path tokens too wide for the box are middle-truncated.
func descriptionBox(palette style.Palette, text string, width int, token style.Token) []string {
	inner := max(width-padCells, 1)
	rows := wrapDescription(palette, token, text, inner)

	out := make([]string, 0, DescriptionLines+1)
	out = append(out, " "+palette.Fg(style.Separator, strings.Repeat(style.SectionSeparator, max(width-padCells, 0))))

	for i := range DescriptionLines {
		line := ""
		if i < len(rows) {
			line = rows[i]
			if i == DescriptionLines-1 && len(rows) > DescriptionLines {
				line = truncate.End(ansi.Strip(line)+style.Ellipsis, inner)
				line = palette.Fg(token, line)
			}
		}

		out = append(out, " "+PadTo(line, inner))
	}

	return out
}

// wrapDescription wraps text at word boundaries to width cells, middle-truncating path tokens that cannot fit and
// ending overlong words with an ellipsis.
//
//nolint:gocognit // word wrapping, path truncation and line flushing in one small helper
func wrapDescription(palette style.Palette, token style.Token, text string, width int) []string {
	var out []string

	for paragraph := range strings.SplitSeq(strings.TrimSpace(text), "\n") {
		current := ""

		flush := func() {
			if current != "" {
				out = append(out, palette.Fg(token, current))
				current = ""
			}
		}

		for word := range strings.FieldsSeq(paragraph) {
			if ansi.StringWidth(word) > width {
				if strings.ContainsAny(word, `/\\`) {
					word = truncate.Path(word, width)
				} else {
					word = truncate.End(word, width)
				}
			}

			if current == "" {
				current = word

				continue
			}

			if ansi.StringWidth(current)+1+ansi.StringWidth(word) <= width {
				current += " " + word
			} else {
				flush()

				current = word
			}
		}

		flush()
	}

	return out
}

// Wrap lays s out at word boundaries, at most width cells per row, painted in token.
func Wrap(palette style.Palette, token style.Token, s string, width int) []string {
	rows := strings.Split(ansi.Wrap(strings.TrimSpace(s), max(width, 1), ""), "\n")

	for i, row := range rows {
		rows[i] = palette.Fg(token, row)
	}

	return rows
}

// Fields lays a label and a plain-text value as a detail row: the label dim in a column of labelWidth cells, the value
// after it, wrapped at spaces under its own first character so long values never push into the label column.
func Fields(palette style.Palette, label, value string, labelWidth, width int, color style.Token) []string {
	room := max(width-labelWidth-1, 1)
	lines := strings.Split(ansi.Wordwrap(value, room, ""), "\n")
	out := make([]string, 0, len(lines))

	for i, line := range lines {
		key := ""
		if i == 0 {
			key = label
		}

		out = append(out, palette.Fg(style.TextMuted, PadRight(key, labelWidth))+" "+
			palette.Fg(color, ansi.Truncate(line, room, style.Ellipsis)))
	}

	return out
}

// PaneText is the width a [Pane]'s lines are laid out at in a frame width cells wide: the frame's border, a gutter of
// blanks on both sides and the scroll bar's column taken off, so the bar sits in the same column everywhere.
func PaneText(width, gutter int) int {
	const scrollCells = 1 // the scroll bar's column

	return max(1, width-BorderCells-gutter*2-scrollCells)
}

// mixFrame is the mixed look's dialog: rounded sides in the separator colour like the composer's box, the title and
// its meta in the top border and, under a title, a blank row.
func mixFrame(palette style.Palette, f Frame, body []string, inner int) []string {
	edge := func(s string) string { return palette.Fg(style.Separator, s) }

	meta := cmp.Or(f.Meta, f.TitleInfo)
	token := cmp.Or(f.TitleToken, style.Primary)
	top := edge(style.FrameTopLeft + style.FrameHorizontal)

	used := 1

	if f.Title != "" {
		title := " " + ansi.Truncate(f.Title, max(0, inner-4), style.Ellipsis) + " " //nolint:mnd // room for the ends
		top += palette.Bold(token, title)
		used += ansi.StringWidth(title)
	}

	tail := ""
	if meta != "" && used+ansi.StringWidth(meta)+3 <= inner {
		tail = " " + meta + " " + edge(style.FrameHorizontal)
	}

	top += edge(strings.Repeat(style.FrameHorizontal, max(0, inner-used-ansi.StringWidth(tail)))) + tail +
		edge(style.FrameTopRight)

	out := make([]string, 0, len(body)+3) //nolint:mnd // the borders and the blank row
	out = append(out, top)

	if f.Title != "" { // the blank row a titled frame keeps under its title, as FrameTop counts
		out = append(out, edge(style.FrameVertical)+strings.Repeat(" ", inner)+edge(style.FrameVertical))
	}

	for _, row := range body {
		out = append(out, edge(style.FrameVertical)+PadTo(row, inner)+edge(style.FrameVertical))
	}

	return append(out, edge(style.FrameBottomLeft+strings.Repeat(style.FrameHorizontal, inner)+style.FrameBottomRight))
}
