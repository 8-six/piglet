// Package ctxwindow is the Context overlay and the context report behind it.
package ctxwindow

import (
	"fmt"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/dialog"
	"github.com/8-six/truffle/frontend/keys"
	"github.com/8-six/truffle/frontend/prune"
	"github.com/8-six/truffle/frontend/quota"
	"github.com/8-six/truffle/frontend/states"
	"github.com/8-six/truffle/frontend/style"
)

// Action is what the frontend does after a key in the Context overlay.
type Action int

// The actions of View.Key.
const (
	None Action = iota
	Close
	Copy
	Refresh
	// OpenItem asks the frontend to read the focused item's file (ItemPath) and hand it to ShowItem.
	OpenItem
)

// View is the Context overlay: the window as a grid of cells, the flat usage list, and a preview page of the biggest
// items of one category. The zero value is ready; Open resets it.
type View struct {
	dialog.Pane

	Data   Data
	Basis  Basis
	Zoom   bool
	Grid   string      // "blocks", "compact" or "off"
	Cursor int         // index into the visible items of the list
	Prune  *prune.Data // the pig-prune report; the Pruning section shows when it has something
	Quota  quota.View
	Now    time.Time // the clock the cache's age is counted against

	depth       dialog.Depth // the preview page is one level down, an item's reading page two
	focus       int          // index into Data.Categories of the preview page
	child       string       // a tool name limits the preview to that sub-row
	item        int          // index into the focused category's Preview of the item the keys are on
	reading     *reading     // the item's full text while its reading page shows
	jump        bool         // the next Render scrolls the Pruning section to the top
	pruningOpen bool
}

// Open starts on the list page with the first item focused.
func (v *View) Open() {
	*v = View{Data: v.Data, Grid: v.Grid, Prune: v.Prune, Quota: v.Quota, Now: v.Now}
	v.Restart()
}

// Previewing reports whether the preview page shows.
func (v *View) Previewing() bool { return v.depth.Deep() }

// Text is what c copies: the item's full text on its reading page, the table as plain text elsewhere.
func (v *View) Text() string {
	if v.Reading() {
		return v.reading.text
	}

	return v.Data.Text(v.Basis)
}

const (
	pad          = 1
	barCells     = 1
	tokenWidth   = 7 // width of the token column
	percentWidth = 6
	minGrid      = 8 // narrower than this cells and the grid is left out
)

//nolint:gochecknoglobals // fixed hints
var (
	listHints = []dialog.Hint{
		dialog.HintChoose,
		{Key: dialog.KeyEnter, Desc: "preview"},
		hintCopy,
		{Key: "w", Desc: "window/content %"},
		{Key: "z", Desc: "zoom"},
		dialog.HintClose,
	}
	hintCopy     = dialog.Hint{Key: "c", Desc: "copy"}
	previewHints = []dialog.Hint{
		dialog.HintChoose, {Key: dialog.KeyEnter, Desc: "open"}, dialog.HintPages, hintCopy, dialog.HintBack,
	}
	readingHints = []dialog.Hint{dialog.HintScroll, dialog.HintPages, hintCopy, dialog.HintBack}
)

// pageLayout is what the page's lines came to: the rows, and where the focusable ones are.
type pageLayout struct {
	lines []string
	// itemLine is the line of each visible item; tableFrom and tableTo bound the list's lines.
	itemLine           []int
	tableFrom, tableTo int
	rowAt              []string // item index of each line from tableFrom, "" for lines with none
	pruneAt            int      // line of the Pruning header, 0 when the section is absent
}

// Render draws the overlay centred in area; hover is the index of the item under the pointer, -1 for none.
func (v *View) Render(palette style.Palette, area dialog.Area, hover int) dialog.Block {
	width, height := dialog.Size(area)
	text := max(1, width-dialog.BorderCells-pad*2-barCells)

	var layout pageLayout

	switch {
	case v.Reading():
		layout = v.readingLines(palette, text)
	case v.Previewing():
		layout = v.previewLines(palette, text, hover)
	default:
		layout = v.listLines(palette, text, hover)
	}

	v.Fit(len(layout.lines), height)

	if v.jump && layout.pruneAt > 0 {
		v.Jump(layout.pruneAt)
	}

	v.jump = false

	focused := v.Cursor
	if v.Previewing() {
		focused = v.item
	}

	v.Reveal(layout.itemLine, focused)

	hints := listHints

	switch {
	case v.Reading():
		hints = readingHints
	case v.Previewing():
		hints = previewHints
	case v.Data.Empty():
		hints = []dialog.Hint{dialog.HintClose}
	default: // the list page
	}

	lines := dialog.Render(palette, width, dialog.Frame{
		Title: "Context", Meta: palette.Fg(style.FgSubtle, v.Data.Model),
		Parts: v.Visible(palette, layout.lines, text, pad),
		Help:  dialog.HelpLine(palette, hints, width-dialog.BorderCells),
	})
	x, y := dialog.Place("", area, width, len(lines))

	return dialog.Block{Lines: lines, X: x, Y: y, List: v.hits(layout)}
}

// Basis is what a percentage is relative to.
type Basis int

// The two bases: the whole window, or the content (what is used).
const (
	OfWindow Basis = iota
	OfContent
)

// Toggled is the other basis.
func (b Basis) Toggled() Basis {
	if b == OfWindow {
		return OfContent
	}

	return OfWindow
}

// Name is how the basis reads in the footer.
func (b Basis) Name() string {
	if b == OfContent {
		return "content"
	}

	return "window"
}

// Percent is tokens as a percentage of the basis; 0 when the basis is empty.
func (d Data) Percent(tokens int, b Basis) float64 {
	base := d.Window
	if b == OfContent {
		base = d.Used
	}

	if base <= 0 {
		return 0
	}

	return float64(tokens) * 100 / float64(base)
}

// Cells assigns each of n cells of the grid to a row id, in row order: every row owns at least one cell when it has
// tokens, and the rest follow the tokens (largest remainder).
func (d Data) Cells(n int) []string {
	rows := d.ChartRows()
	if n <= 0 || len(rows) == 0 {
		return nil
	}

	total := 0
	for _, r := range rows {
		total += r.Tokens
	}

	if total <= 0 {
		return nil
	}

	counts := apportion(rows, total, n)
	out := make([]string, 0, n)

	for i, r := range rows {
		for range counts[i] {
			out = append(out, r.ID)
		}
	}

	return out
}

// apportion splits n cells over the rows by tokens, at least one for a row with tokens.
func apportion(rows []Row, total, n int) []int {
	counts := make([]int, len(rows))
	remainders := make([]float64, len(rows))
	given := 0

	for i, r := range rows {
		exact := float64(r.Tokens) * float64(n) / float64(total)
		counts[i] = int(exact)
		remainders[i] = exact - float64(counts[i])

		if r.Tokens > 0 && counts[i] == 0 {
			counts[i], remainders[i] = 1, -1
		}

		given += counts[i]
	}

	for ; given < n; given++ {
		counts[argmax(remainders)]++
	}

	for ; given > n; given-- {
		counts[argmax(floats(counts))]--
	}

	return counts
}

// argmax is the index of the first largest value; a value taken is set to -1 so the next call picks another.
func argmax(values []float64) int {
	best := 0

	for i := range values {
		if values[i] > values[best] {
			best = i
		}
	}

	values[best] = -1

	return best
}

func floats(counts []int) []float64 {
	out := make([]float64, len(counts))
	for i, c := range counts {
		out[i] = float64(c)
	}

	return out
}

// CellTokens is how many tokens one of n cells stands for.
func (d Data) CellTokens(n int) int {
	if n <= 0 {
		return 0
	}

	base := d.Window
	if base <= 0 {
		base = d.Used
	}

	return base / n
}

// reading is an item's full text, shown on the reading page below the preview.
type reading struct {
	item Item
	text string
}

// Reading reports whether an item's reading page shows.
func (v *View) Reading() bool { return v.reading != nil }

// ItemPath is the file of the item the preview's keys are on, and whether it has one.
func (v *View) ItemPath() (string, bool) {
	it, ok := v.focusedItem()
	if !ok || it.Path == "" {
		return "", false
	}

	return it.Path, true
}

// ShowItem opens the reading page of the focused item with its full text.
func (v *View) ShowItem(text string) {
	it, ok := v.focusedItem()
	if !ok || v.Reading() {
		return
	}

	v.reading = &reading{item: it, text: text}
	v.Rewind()
	v.depth.Push()
}

// ClickItem puts the preview's keys on the item at index and reports whether there is one, for the frontend to open.
func (v *View) ClickItem(index int) bool {
	if !v.Previewing() || v.Reading() || index < 0 || index >= len(v.preview()) {
		return false
	}

	v.item = index

	return true
}

// Choose focuses the category and shows its preview.
func (v *View) Choose(index int) {
	if index < 0 || index >= len(v.Data.Categories) {
		return
	}

	id := v.Data.Categories[index].ID
	if at := slices.IndexFunc(v.items(), func(it entry) bool { return it.row.ID == id }); at >= 0 {
		v.Cursor = at
	}

	v.focus, v.item, v.child = index, 0, ""
	v.Rewind()
	v.depth.Push()
}

// Click opens the preview of the item at index.
func (v *View) Click(index int) {
	items := v.items()
	if v.Previewing() || index < 0 || index >= len(items) {
		return
	}

	v.Cursor = index

	v.activate()
}

// Key handles one key press. taken is false for what must reach PiG: terminal replies and ctrl+c.
func (v *View) Key(input string) (act Action, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return None, false
	}

	if k.Release {
		return None, true
	}

	if k.Plain() {
		return v.plain(k.Text), true
	}

	cmd := dialog.Bind(k)

	if cmd == dialog.CmdClose || (k.Name == keys.Backspace && v.Previewing()) {
		if v.back() {
			return Close, true
		}

		return None, true
	}

	return v.command(cmd), true
}

// ShowPruning scrolls the next Render to the Pruning section, which the Pruning command of ctrl+p asks for.
func (v *View) ShowPruning() { v.pruningOpen, v.jump = true, true }

// preview is the focused category's items.
func (v *View) preview() []Item {
	return v.previewCategory().Preview
}

// previewCategory projects a tool's sub-row onto the same preview page used by its parent category.
func (v *View) previewCategory() Category {
	if v.focus < 0 || v.focus >= len(v.Data.Categories) {
		return Category{}
	}

	cat := v.Data.Categories[v.focus]

	for _, child := range cat.Children {
		if child.Label != v.child {
			continue
		}

		items := child.Preview
		if items == nil {
			items = slices.DeleteFunc(slices.Clone(cat.Preview), func(it Item) bool { return it.Title != child.Label })
		}

		return Category{Label: child.Label, Tokens: child.Tokens, Preview: items}
	}

	return cat
}

func (v *View) focusedItem() (Item, bool) {
	items := v.preview()
	if v.item < 0 || v.item >= len(items) {
		return Item{}, false
	}

	return items[v.item], true
}

// moveItem steps the preview's keys over the items, as a list's cursor moves.
func (v *View) moveItem(cmd dialog.Command) {
	v.item = max(dialog.Step(len(v.preview()), v.item, cmd), 0)
	v.Follow()
}

// readingLines is the reading page: the item's title and size, then its whole text wrapped to the width.
func (v *View) readingLines(palette style.Palette, text int) pageLayout {
	r := v.reading

	layout := pageLayout{lines: []string{
		dialog.SectionHeader(palette, strings.ReplaceAll(r.item.Title, "\n", " "), text),
		palette.Fg(style.FgSubtle, style.Short(r.item.Tokens)+" tokens"), "",
	}}

	for line := range strings.SplitSeq(strings.TrimRight(r.text, "\n"), "\n") {
		for _, piece := range wrapRunes(strings.TrimRight(line, " \t\r"), text) {
			layout.lines = append(layout.lines, palette.Fg(style.FgBase, piece))
		}
	}

	return layout
}

// plain acts on a typed character: the overlay's own letters, and the reading keys every viewer has.
func (v *View) plain(text string) Action {
	switch text {
	case "q":
		if v.back() {
			return Close
		}
	case "c":
		return Copy
	case "r":
		return Refresh
	case "w":
		v.Basis = v.Basis.Toggled()
	case "z":
		v.Zoom = !v.Zoom
		v.Follow()
	case "p":
		v.previewOrBack()
	default:
		return v.command(dialog.ReadingCommand(text))
	}

	return None
}

// command moves the focus on the list page, moves over the items on the preview page, and scrolls the reading page.
func (v *View) command(cmd dialog.Command) Action {
	switch {
	case v.Reading():
		v.scrollPreview(cmd)

		return None
	case v.Previewing():
		return v.previewCommand(cmd)
	}

	switch cmd { //nolint:exhaustive // only the moves and select act on the list
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdPageUp, dialog.CmdPageDown, dialog.CmdTop, dialog.CmdBottom:
		v.move(cmd)
	case dialog.CmdSelect:
		v.activate()
	default:
	}

	return None
}

// previewCommand moves the keys over the preview's items, opens the focused one on select, and scrolls by pages.
func (v *View) previewCommand(cmd dialog.Command) Action {
	switch cmd { //nolint:exhaustive // the rest do nothing on the preview
	case dialog.CmdUp, dialog.CmdDown, dialog.CmdTop, dialog.CmdBottom:
		v.moveItem(cmd)
	case dialog.CmdPageUp, dialog.CmdPageDown:
		v.scrollPreview(cmd)
	case dialog.CmdSelect:
		if _, ok := v.focusedItem(); ok {
			return OpenItem
		}
	default:
	}

	return None
}

func (v *View) move(cmd dialog.Command) {
	v.Cursor = max(dialog.Step(len(v.items()), v.Cursor, cmd), 0)
	v.Follow()
}

// scrollPreview scrolls the preview page by a move command.
func (v *View) scrollPreview(cmd dialog.Command) {
	switch cmd { //nolint:exhaustive // only the moves scroll
	case dialog.CmdUp:
		v.Scroll(-1)
	case dialog.CmdDown:
		v.Scroll(1)
	case dialog.CmdPageUp:
		v.Page(-1)
	case dialog.CmdPageDown:
		v.Page(1)
	case dialog.CmdTop:
		v.Top()
	case dialog.CmdBottom:
		v.Bottom()
	default:
	}
}

// previewOrBack opens the focused category or returns to the list.
func (v *View) previewOrBack() {
	if v.Previewing() {
		v.back()

		return
	}

	v.activate()
}

func (v *View) activate() {
	it, ok := v.current()
	if !ok {
		return
	}

	if it.pruning {
		v.pruningOpen = !v.pruningOpen

		return
	}

	if it.row.Index < 0 {
		return
	}

	cursor := v.Cursor
	v.Choose(it.row.Index)
	v.Cursor = cursor

	if it.child != nil {
		v.child = it.child.Label
	}
}

// back leaves the reading or the preview page, and reports true on the list page, where esc closes the overlay.
func (v *View) back() (closed bool) {
	if v.depth.Back() {
		return true
	}

	if v.reading != nil {
		v.reading = nil
		v.Follow()

		return false
	}

	v.item = 0

	v.Restart()

	return false
}

// listLines is the list page: the headline figure, the grid with the size of one cell, the usage table with its
// column labels, and the Pruning section. The grid carries no legend of its own: every colour it draws has a row in
// the table, with the same swatch, so the table is the legend.
func (v *View) listLines(palette style.Palette, text, hover int) pageLayout {
	var layout pageLayout

	if v.Data.Empty() {
		layout.lines = states.Empty(palette, "No context data yet",
			"The truffle-core extension writes it after the first turn.", text)

		v.addPruning(palette, text, hover, &layout)
		v.addQuota(palette, text, &layout)

		return layout
	}

	layout.lines = append(layout.lines, v.headline(palette, text))

	if v.Grid != "off" {
		layout.lines = append(layout.lines, v.gridLines(palette, text)...)
	}

	layout.lines = append(layout.lines, "", v.usageHeader(palette, text))
	layout.tableFrom = len(layout.lines)

	v.table(palette, text, hover, &layout)
	v.addPruning(palette, text, hover, &layout)

	v.Cursor = min(max(v.Cursor, 0), max(len(layout.itemLine)-1, 0))

	layout.tableTo = layout.tableFrom + len(layout.rowAt)

	v.addQuota(palette, text, &layout)

	return layout
}

// headline is the one figure the overlay is opened for: "1k of 128k tokens used" on the left and the share of the
// window on the right, in the same column as the table's percentages.
func (v *View) headline(palette style.Palette, text int) string {
	prefix := ""
	if v.Data.Estimated {
		prefix = "~"
	}

	left := palette.Bold(style.FgBase, prefix+style.Short(v.Data.Used)) + palette.Fg(style.FgSubtle, " tokens used")
	right := ""

	if v.Data.Window > 0 {
		left = palette.Bold(style.FgBase, prefix+style.Short(v.Data.Used)) +
			palette.Fg(style.FgSubtle, " of "+style.Short(v.Data.Window)+" tokens used")
		right = palette.Bold(style.FgBase, style.Percent(v.Data.Percent(v.Data.Used, OfWindow)))
	}

	gap := max(text-ansi.StringWidth(left)-ansi.StringWidth(right), 1)

	return ansi.Truncate(left+strings.Repeat(" ", gap)+right, text, style.Ellipsis)
}

// shade is a category's colour: one theme token, or halfway between two.
type shade struct{ from, to style.Token }

// categoryShades gives every category its own colour, as the map and the list draw one glyph for all.
var categoryShades = map[string]shade{ //nolint:gochecknoglobals // fixed colours
	"system": {style.Primary, ""}, "instructions": {style.Secondary, ""}, "skills": {style.Info, ""},
	"builtin": {style.Success, ""}, IDCustom: {style.Warning, ""}, "calls": {style.Success, style.Info},
	"output": {style.Warning, style.Error}, "user": {style.FgBase, ""}, "assistant": {style.Primary, style.FgBase},
	IDCompacted: {style.Info, style.FgBase}, IDBuffer: {style.FgSubtle, ""},
}

// categoryCell draws used space and the buffer as blocks over a quiet free-space track.
func categoryCell(palette style.Palette, id string) string {
	if id == IDFree {
		return palette.Track(style.BarTrack)
	}

	text := style.Cell

	sh, ok := categoryShades[id]

	switch {
	case !ok:
		return palette.Fg(style.FgMoreSubtle, text)
	case sh.to == "":
		return palette.Fg(sh.from, text)
	default:
		return palette.Mix(sh.from, sh.to, halfway, text)
	}
}

const halfway = 50

// cellWidth is the display width of a map glyph.
const cellWidth = 1

// usageHeader is the Usage section's rule with the column labels at its right end, each over its column; the
// percentages are of the window or of the used tokens, as the w key toggles and the help row says.
func (v *View) usageHeader(palette style.Palette, text int) string {
	labels := fmt.Sprintf("%*s%*s", tokenWidth, "tokens", percentWidth, "%")
	title := "Window usage"

	if v.Basis == OfContent {
		title = "Content usage"
	}

	room := text - ansi.StringWidth(title) - 1 - ansi.StringWidth(labels) - 1
	if room < 1 {
		return dialog.SectionHeader(palette, title, text)
	}

	rule := palette.Fg(style.Separator, strings.Repeat(style.SectionSeparator, room))

	return palette.Bold(style.TextMuted, title+" ") + rule + " " + palette.Fg(style.FgMostSubtle, labels)
}

// gridShape is the cells across and down for text cells of room: as many as fit the width, a glyph each, and a height
// that depends on the mode.
func (v *View) gridShape(text int) (cols, rows int) {
	rows = 3
	if v.Grid == "compact" {
		rows = 1
	}

	if v.Zoom {
		rows = 6
	}

	return text / cellWidth, rows
}

// gridLines is the grid of cells, then the map of glyphs and the size of one cell.
func (v *View) gridLines(palette style.Palette, text int) []string {
	cols, rows := v.gridShape(text)
	if cols < minGrid {
		return nil
	}

	cells := v.Data.Cells(cols * rows)
	if len(cells) == 0 {
		return nil
	}

	out := make([]string, 0, rows+1)

	for r := range rows {
		glyphs := make([]string, 0, cols)

		for c := range cols {
			id := cells[r*cols+c]
			glyph := categoryCell(palette, id)

			glyphs = append(glyphs, glyph)
		}

		out = append(out, strings.Join(glyphs, ""))
	}

	if v.Zoom {
		return out
	}

	return append(out, v.cellCaption(palette, cols*rows))
}

const (
	previewExcerptLines = 6
	previewIndent       = 2
	childIndent         = 4 // two cells in from the parent's label
)

// cellCaption says what one cell of the grid stands for; the table below names the colours.
func (v *View) cellCaption(palette style.Palette, cells int) string {
	size := v.Data.CellTokens(cells)

	return palette.Fg(style.FgMostSubtle, "~"+style.Short(size)+" tokens per cell")
}

// previewLines is the preview page: the category's sub-rows, then its biggest items with the start of each.
func (v *View) previewLines(palette style.Palette, text, hover int) pageLayout {
	var layout pageLayout

	if v.focus < 0 || v.focus >= len(v.Data.Categories) {
		return layout
	}

	cat := v.previewCategory()

	layout.lines = append(layout.lines, dialog.SectionHeader(palette, cat.Label, text),
		palette.Fg(style.FgSubtle, fmt.Sprintf("%s tokens (%s of the %s)", style.Short(cat.Tokens),
			style.Percent(v.Data.Percent(cat.Tokens, v.Basis)), v.Basis.Name())), "")

	if len(cat.Preview) == 0 {
		return pageLayout{lines: append(layout.lines, palette.Fg(style.FgMostSubtle, "Nothing to preview."))}
	}

	layout.lines = append(layout.lines, dialog.SectionHeader(palette, "Largest items", text))
	layout.tableFrom = len(layout.lines)

	for i, item := range cat.Preview {
		id := strconv.Itoa(i)

		layout.itemLine = append(layout.itemLine, len(layout.lines))
		layout.lines = append(layout.lines, v.previewTitle(palette, item, text, i, hover))
		layout.rowAt = append(layout.rowAt, id)

		shown := 0

		for line := range strings.SplitSeq(item.Excerpt, "\n") {
			for _, piece := range wrapRunes(strings.TrimRight(line, " \t\r"), max(text-previewIndent, 1)) {
				if shown == previewExcerptLines {
					break
				}

				layout.lines = append(layout.lines, strings.Repeat(" ", previewIndent)+palette.Fg(style.FgMostSubtle, piece))
				layout.rowAt = append(layout.rowAt, id)
				shown++
			}
		}

		layout.lines = append(layout.lines, "")
		layout.rowAt = append(layout.rowAt, "")
	}

	layout.tableTo = len(layout.lines)

	return layout
}

// wrapRunes wraps s to width cells at word ends, breaking a word only when it is wider than width.
func wrapRunes(s string, width int) []string {
	if s == "" {
		return []string{""}
	}

	return strings.Split(ansi.Wrap(s, max(width, 1), ""), "\n")
}

// previewTitle is an item's title row on the preview page: the name and the size, marked as a list's focused row when
// the keys are on it and lit when the pointer is.
func (v *View) previewTitle(palette style.Palette, item Item, text, index, hover int) string {
	name := ansi.Truncate(strings.ReplaceAll(item.Title, "\n", " "), max(text-tokenWidth-1, 1), style.Ellipsis)
	title := palette.Bold(style.FgBase, name)
	size := palette.Fg(style.FgSubtle, fmt.Sprintf("%*s", tokenWidth, style.Short(item.Tokens)))
	gap := max(text-ansi.StringWidth(title)-ansi.StringWidth(size), 1)
	row := title + strings.Repeat(" ", gap) + size

	switch index {
	case v.item:
		return palette.Fill(style.SelBg, style.SelFg, ansi.Strip(row))
	case hover:
		return palette.FgHover(style.FgBase, ansi.Strip(row))
	default:
		return row
	}
}

// addPruning ends the page with the Pruning section, after a blank line, and notes where it starts.
func (v *View) addPruning(palette style.Palette, text, hover int, layout *pageLayout) {
	if v.Prune == nil || !v.Prune.Shown() {
		return
	}

	if len(layout.lines) > 0 {
		layout.lines = append(layout.lines, "")
		if layout.tableFrom > 0 {
			layout.rowAt = append(layout.rowAt, "")
		}
	}

	if layout.tableFrom == 0 {
		layout.tableFrom = len(layout.lines)
	}

	glyph := style.DisclosureClosed
	if v.pruningOpen {
		glyph = style.DisclosureOpen
	}

	layout.pruneAt = len(layout.lines)
	at := len(layout.itemLine)
	header := dialog.SectionHeader(palette, glyph+" Pruning", text)

	layout.itemLine = append(layout.itemLine, len(layout.lines))
	layout.rowAt = append(layout.rowAt, strconv.Itoa(at))
	layout.lines = append(layout.lines, v.markLine(palette, header, v.markOf(at, hover)))
	layout.tableTo = len(layout.lines)

	if v.pruningOpen {
		lines := prune.Lines(palette, *v.Prune, v.Now, text)
		layout.lines = append(layout.lines, lines[1:]...)
	}
}

func (v *View) addQuota(palette style.Palette, text int, layout *pageLayout) {
	if lines := v.Quota.SummaryLines(palette, text); len(lines) > 0 {
		layout.lines = append(layout.lines, "")
		layout.lines = append(layout.lines, lines...)
	}
}

// Data is the window split into categories. Free space is what the window keeps beyond Used and Buffer.
type Data struct {
	Model     string `json:"model,omitempty"`
	Window    int    `json:"window"`
	Used      int    `json:"used"`
	Estimated bool   `json:"estimated,omitempty"` // PiG gave no count, so Used is the sum of the estimates
	// Buffer is the room reserved for the next compaction.
	Buffer     int        `json:"buffer,omitempty"`
	Categories []Category `json:"categories"`
}

// Category is one slice of the window, with sub-rows and the biggest items for the preview page.
type Category struct {
	ID       string  `json:"id"`
	Label    string  `json:"label"`
	Tokens   int     `json:"tokens"`
	Children []Child `json:"children,omitempty"`
	Preview  []Item  `json:"preview,omitempty"`
}

// Child is a sub-row, such as one tool of the tool output.
type Child struct {
	Label   string `json:"label"`
	Tokens  int    `json:"tokens"`
	Preview []Item `json:"preview,omitempty"`
}

// Item is one of the biggest things of a category: a message, a file, a tool output.
type Item struct {
	Title   string `json:"title"`
	Tokens  int    `json:"tokens"`
	Excerpt string `json:"excerpt,omitempty"`
	// Path is the file holding the item's full text, which the reading page shows; "" when the extension saved none.
	Path string `json:"path,omitempty"`
}

// The ids of the rows that are not categories of the file.
const (
	IDBuffer = "buffer"
	IDFree   = "free"
	// IDCompacted is the category of the summary a compaction left.
	IDCompacted = "compacted"
)

// IDCustom is the id of the category of the extensions' tools, which the list labels "Extension tools".
const IDCustom = "custom"

// Row is one line of the category list.
type Row struct {
	ID       string
	Label    string
	Tokens   int
	Children []Child
	// Index is the position in Data.Categories, -1 for the buffer and free space, which have no preview.
	Index int
}

// Empty reports whether there is nothing to show.
func (d Data) Empty() bool { return d.Window <= 0 && len(d.Categories) == 0 }

// Free is the room left after the used tokens and the compaction buffer.
func (d Data) Free() int { return max(d.Window-d.Used-d.Buffer, 0) }

// Rows are the categories in display order, followed by the auto-compact buffer.
func (d Data) Rows() []Row {
	order := []string{"system", "instructions", "skills", "builtin", IDCustom, "calls", "output", "user", "assistant"}
	rows := make([]Row, 0, len(d.Categories)+1)

	for i, c := range d.Categories {
		label := c.Label
		if c.ID == IDCustom {
			label = "Extension tools"
		}

		rows = append(rows, Row{ID: c.ID, Label: label, Tokens: c.Tokens, Children: c.Children, Index: i})
	}

	slices.SortStableFunc(rows, func(a, b Row) int {
		rank := func(id string) int {
			if i := slices.Index(order, id); i >= 0 {
				return i
			}

			return len(order)
		}

		return rank(a.ID) - rank(b.ID)
	})

	if d.Buffer > 0 {
		rows = append(rows, Row{ID: IDBuffer, Label: "Auto-compact buffer", Tokens: d.Buffer, Index: -1})
	}

	return rows
}

// ChartRows are the rows the map stands for: the categories in display order, then free space when the window is
// known and the auto-compact buffer after it.
func (d Data) ChartRows() []Row {
	rows := d.Rows()
	if d.Window <= 0 {
		return rows
	}

	at := len(rows)
	if at > 0 && rows[at-1].ID == IDBuffer {
		at--
	}

	return slices.Insert(rows, at, Row{ID: IDFree, Label: "Free space", Tokens: d.Free(), Index: -1})
}

// Summary is "127.1k/272k (47%)" for the title, or the tokens alone when the window is unknown.
func (d Data) Summary() string {
	prefix := ""
	if d.Estimated {
		prefix = "~"
	}

	if d.Window <= 0 {
		return prefix + style.Short(d.Used)
	}

	share := style.Percent(d.Percent(d.Used, OfWindow))

	return fmt.Sprintf("%s%s/%s (%s)", prefix, style.Short(d.Used), style.Short(d.Window), share)
}

// Text is the table as plain text, for the clipboard.
func (d Data) Text(b Basis) string {
	var out strings.Builder

	title := "Context"
	if d.Model != "" {
		title += " " + d.Model
	}

	fmt.Fprintf(&out, "%s %s\n", title, d.Summary())

	for _, r := range d.Rows() {
		fmt.Fprintf(&out, "%-22s %8s %6s\n", r.Label, style.Short(r.Tokens), style.Percent(d.Percent(r.Tokens, b)))

		for _, c := range r.Children {
			fmt.Fprintf(&out, "  %-20s %8s %6s\n", c.Label, style.Short(c.Tokens), style.Percent(d.Percent(c.Tokens, b)))
		}
	}

	note := ""
	if d.Estimated {
		note = "Token counts are approximate.\n"
	}

	fmt.Fprintf(&out, "Percentages are relative to the %s.\n%s", b.Name(), note)

	return out.String()
}

type entry struct {
	row     Row
	child   *Child
	pruning bool
}

func (v *View) items() []entry {
	rows := v.Data.Rows()
	items := make([]entry, 0, len(rows))

	for _, row := range rows {
		items = append(items, entry{row: row})

		for i := range row.Children {
			items = append(items, entry{row: row, child: &row.Children[i]})
		}
	}

	if v.Prune != nil && v.Prune.Shown() {
		items = append(items, entry{pruning: true})
	}

	return items
}

func (v *View) current() (entry, bool) {
	items := v.items()
	if len(items) == 0 {
		return entry{}, false
	}

	return items[min(max(v.Cursor, 0), len(items)-1)], true
}

// rowMark is how a row stands out.
type rowMark int

const (
	markNone rowMark = iota
	markFocus
	markHover
)

// itemLine draws a category with the same selection colours as other lists. The swatch keeps its colour on the
// focused row too, so the row still matches its cells in the grid.
func (v *View) itemLine(palette style.Palette, it entry, text int, mark rowMark) string {
	return v.swatchLine(palette, it.row.ID, it.row.Label, it.row.Tokens, text, mark)
}

// swatchLine is a focus gutter, a swatch and the label with figures aligned to the column headings.
func (v *View) swatchLine(palette style.Palette, id, label string, tokens, text int, mark rowMark) string {
	swatch := categoryCell(palette, id) + " "
	rest := max(text-ansi.StringWidth(swatch), 1)
	line := v.figures(palette, palette.Fg(style.FgBase, label), tokens, rest, style.FgSubtle)

	return swatch + v.markLine(palette, line, mark)
}

func (v *View) markLine(palette style.Palette, line string, mark rowMark) string {
	if mark == markFocus {
		return palette.Fill(style.SelBg, style.SelFg, ansi.Strip(line))
	}

	if mark == markHover {
		return palette.FgHover(style.FgBase, ansi.Strip(line))
	}

	return line
}

func (v *View) childLine(palette style.Palette, child Child, text int, mark rowMark) string {
	left := strings.Repeat(" ", childIndent) + palette.Fg(style.FgMostSubtle, child.Label)

	return v.markLine(palette, v.figures(palette, left, child.Tokens, text, style.FgMostSubtle), mark)
}

// figures separates the label from the token and percentage columns with whitespace.
func (v *View) figures(palette style.Palette, left string, tokens, text int, figures style.Token) string {
	percent := style.Percent(v.Data.Percent(tokens, v.Basis))
	right := palette.Fg(figures, fmt.Sprintf("%*s", tokenWidth, style.Short(tokens))) +
		palette.Fg(style.FgMostSubtle, fmt.Sprintf("%*s", percentWidth, percent))

	room := max(text-ansi.StringWidth(right), 0)
	left = ansi.Truncate(left, max(room-1, 0), style.Ellipsis)

	return dialog.PadTo(left, room) + right
}

// table appends one line per visible item and per child of an open row, noting where each item's line is.
func (v *View) table(palette style.Palette, text, hover int, layout *pageLayout) {
	for i, it := range v.items() {
		if it.pruning {
			break
		}

		layout.itemLine = append(layout.itemLine, len(layout.lines))
		layout.rowAt = append(layout.rowAt, strconv.Itoa(i))

		mark := v.markOf(i, hover)
		if it.child == nil {
			layout.lines = append(layout.lines, v.itemLine(palette, it, text, mark))
		} else {
			layout.lines = append(layout.lines, v.childLine(palette, *it.child, text, mark))
		}
	}

	// Free space has no preview, so it takes no focus, but it has cells in the grid and so a row here.
	if v.Data.Window > 0 {
		layout.lines = append(layout.lines, v.swatchLine(palette, IDFree, "Free space", v.Data.Free(), text, markNone))
		layout.rowAt = append(layout.rowAt, "")
	}
}

// markOf is how an item stands out: focused by the keys, or hovered by the pointer.
func (v *View) markOf(index, hover int) rowMark {
	switch index {
	case v.Cursor:
		return markFocus
	case hover:
		return markHover
	default:
		return markNone
	}
}

// hits names the item rows in view, so a click can tell which it landed on. The list's lines are contiguous.
func (v *View) hits(layout pageLayout) *dialog.ListHit {
	if v.Reading() || layout.tableTo <= layout.tableFrom {
		return nil
	}

	from, to := max(layout.tableFrom, v.Offset()), min(layout.tableTo, v.Offset()+v.Rows())
	if to <= from {
		return nil
	}

	ids := slices.Clone(layout.rowAt[from-layout.tableFrom : to-layout.tableFrom])

	return &dialog.ListHit{Top: dialog.FrameTop + from - v.Offset(), Rows: ids, Selected: -1}
}
