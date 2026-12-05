package dialog

import (
	"slices"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/pig-crush/frontend/contextdata"
	"github.com/8-six/pig-crush/frontend/keys"
	"github.com/8-six/pig-crush/frontend/style"
)

// ContextAction is what the frontend does after a key in the Context overlay.
type ContextAction int

// The actions of ContextView.Key.
const (
	ContextNone ContextAction = iota
	ContextClose
	ContextCopy
	ContextRefresh
)

// ContextView is the Context overlay: the window as a grid of cells, the category list, and a preview page of the
// biggest items of one category. The zero value is ready; Open resets it.
type ContextView struct {
	Data    contextdata.Data
	Basis   contextdata.Basis
	Zoom    bool
	Grid    string // "blocks", "compact" or "off"
	Preview bool   // the preview page shows
	Focus   int    // index into Data.Categories

	offset      int
	total, view int  // measured by the last Render, so scrolling can clamp
	follow      bool // the next Render scrolls the focused row into view
}

// Open starts on the list page with the first category focused.
func (v *ContextView) Open() {
	*v = ContextView{Data: v.Data, Grid: v.Grid, follow: true}
}

// Scroll moves the content by delta rows.
func (v *ContextView) Scroll(delta int) {
	v.follow = false
	v.offset = min(max(v.offset+delta, 0), max(0, v.total-v.view))
}

// Page scrolls by whole pages.
func (v *ContextView) Page(pages int) { v.Scroll(pages * max(1, v.view-1)) }

// Top and Bottom jump to either end.
func (v *ContextView) Top() { v.Scroll(-v.total) }

// Bottom jumps to the last row.
func (v *ContextView) Bottom() { v.Scroll(v.total) }

// Choose focuses the category and shows its preview.
func (v *ContextView) Choose(index int) {
	if index < 0 || index >= len(v.Data.Categories) {
		return
	}

	v.Focus, v.Preview, v.offset = index, true, 0
}

// Key handles one key press. taken is false for what must reach PiG: terminal replies and ctrl+c.
func (v *ContextView) Key(input string) (act ContextAction, taken bool) {
	k, ok := keys.Parse(input)
	if !ok || k.Char("c") {
		return ContextNone, false
	}

	if k.Release {
		return ContextNone, true
	}

	if k.Plain() {
		return v.plain(k.Text), true
	}

	if k.Name == keys.Backspace && v.Preview {
		v.Preview, v.offset = false, 0

		return ContextNone, true
	}

	v.command(Bind(k))

	if Bind(k) == CmdClose && !v.Preview {
		return ContextClose, true
	}

	if Bind(k) == CmdClose {
		v.Preview, v.offset = false, 0
		v.follow = true
	}

	return ContextNone, true
}

// readingCommands are the reading keys every viewer has, as the commands they stand for.
//
//nolint:gochecknoglobals // key table
var readingCommands = map[string]Command{"j": CmdDown, "k": CmdUp, "g": CmdTop, "G": CmdBottom}

// ContextText is the table as plain text, for the clipboard.
func (v *ContextView) ContextText() string { return v.Data.Text(v.Basis) }

const (
	contextPad     = 1
	contextBar     = 1
	contextTokens  = 7 // width of the token column
	contextPercent = 6
	contextMinGrid = 8 // narrower than this cells and the grid is left out
)

// Glyphs of the grid and the list: plain Unicode, one cell wide.
const (
	glyphFree      = "░"
	glyphBuffer    = "▞"
	glyphCompacted = "▤"
	glyphLeader    = "·"
	glyphFocus     = "›"
)

//nolint:gochecknoglobals // one glyph per category, so the grid reads without colour
var categoryGlyphs = map[string]string{
	"system": "█", "instructions": "▓", "skills": "▲", "builtin": "■", "custom": "◆", "user": "●", "assistant": "◉",
	"calls": "▪", "output": "▒", contextdata.IDCompacted: glyphCompacted,
	contextdata.IDBuffer: glyphBuffer, contextdata.IDFree: glyphFree,
}

func categoryGlyph(id string) string {
	if g, ok := categoryGlyphs[id]; ok {
		return g
	}

	return "◌"
}

// shade is a category's colour: one theme token, or halfway between two.
type shade struct{ from, to style.Token }

//nolint:gochecknoglobals // one fixed colour per category
var categoryShades = map[string]shade{
	"system": {style.Primary, ""}, "instructions": {style.Secondary, ""}, "skills": {style.Info, ""},
	"builtin": {style.Success, ""}, "custom": {style.Warning, ""}, "user": {style.FgBase, ""},
	"assistant": {style.Primary, style.FgBase}, "calls": {style.Success, style.Info},
	"output": {style.Warning, style.Error}, contextdata.IDBuffer: {style.FgSubtle, ""},
	contextdata.IDFree: {style.FgMostSubtle, ""},
}

// categoryPaint colours text for a category with theme tokens only: each category has a fixed one.
func categoryPaint(palette style.Palette, id, text string) string {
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

//nolint:gochecknoglobals // fixed hints
var (
	contextHints = []Hint{
		{keyArrows, "choose"},
		{keyEnter, "preview"},
		{"c", "copy"},
		{"w", "window/content %"},
		{"z", "zoom"},
		{keyEsc, descClose},
	}
	contextPreviewHints = []Hint{{keyArrows, descScroll}, {"c", "copy"}, {keyEsc, "back"}}
)

// cellWidth is a glyph and a space.
const cellWidth = 2

// contextLayout is what the page's lines came to: the rows, and where the focusable ones are.
type contextLayout struct {
	lines []string
	// rowLine is the line of each category's row, -1 when it has none; tableFrom and tableTo bound the list's lines.
	rowLine            []int
	tableFrom, tableTo int
	rowAt              []string // category index of each line from tableFrom, "" for lines with none
}

// Render draws the overlay centred in the screen; hover is the index of the category under the pointer, -1 for none.
func (v *ContextView) Render(palette style.Palette, columns, rows, hover int) Block {
	width, height := Size(columns, rows)
	text := max(1, width-borderCells-contextPad*2-contextBar)

	var layout contextLayout
	if v.Preview {
		layout = v.previewLines(palette, text)
	} else {
		layout = v.listLines(palette, text, hover)
	}

	v.total, v.view = len(layout.lines), max(1, height-skillChrome)
	v.reveal(layout)

	hints := contextHints
	if v.Preview {
		hints = contextPreviewHints
	}

	lines := Render(palette, width, Frame{
		Title:     "Context",
		TitleInfo: v.titleInfo(palette),
		Parts:     v.visible(palette, layout, text),
		Help:      HelpLine(palette, hints, width-borderCells),
	})
	x, y := Place("", columns, rows, width, len(lines))

	return Block{Lines: lines, X: x, Y: y, List: v.hits(layout)}
}

func (v *ContextView) move(cmd Command) {
	v.Focus = max(Step(len(v.Data.Categories), v.Focus, cmd), 0)
	v.follow = true
}

// plain acts on a typed character: the overlay's own letters, and the reading keys every viewer has.
func (v *ContextView) plain(text string) ContextAction {
	switch text {
	case "q":
		if !v.Preview {
			return ContextClose
		}

		v.Preview, v.offset, v.follow = false, 0, true
	case "c":
		return ContextCopy
	case "r":
		return ContextRefresh
	case "w":
		v.Basis = v.Basis.Toggled()
	case "z":
		v.Zoom, v.follow = !v.Zoom, true
	case "p":
		v.Preview, v.offset, v.follow = !v.Preview, 0, true
	default:
		v.command(readingCommands[text])
	}

	return ContextNone
}

// command moves the focus on the list page, and scrolls on the preview page.
func (v *ContextView) command(cmd Command) {
	if v.Preview {
		switch cmd { //nolint:exhaustive // only the moves scroll
		case CmdUp:
			v.Scroll(-1)
		case CmdDown:
			v.Scroll(1)
		case CmdPageUp:
			v.Page(-1)
		case CmdPageDown:
			v.Page(1)
		case CmdTop:
			v.Top()
		case CmdBottom:
			v.Bottom()
		default:
		}

		return
	}

	switch cmd { //nolint:exhaustive // only the moves and select act on the list
	case CmdUp, CmdDown, CmdPageUp, CmdPageDown, CmdTop, CmdBottom:
		v.move(cmd)
	case CmdSelect:
		v.Choose(v.Focus)
	default:
	}
}

// gridShape is the cells across and down for text cells of room, two cells of text per grid cell.
func (v *ContextView) gridShape(text int) (cols, rows int) {
	maxCols, rows := 30, 8

	switch {
	case v.Grid == "compact" && !v.Zoom:
		maxCols, rows = 20, 4
	case v.Zoom && v.Grid != "compact":
		maxCols, rows = 48, 14
	default:
	}

	return min(maxCols, text/cellWidth), rows
}

// titleInfo is the model and the used figures right of the title.
func (v *ContextView) titleInfo(palette style.Palette) string {
	info := " " + palette.Fg(style.FgBase, v.Data.Summary())
	if v.Data.Model != "" {
		info = " " + palette.Fg(style.FgMostSubtle, v.Data.Model) + info
	}

	return info
}

// header is "Title ─────" to width cells, the section header of Crush's dialogs.
func (v *ContextView) header(palette style.Palette, title string, width int) string {
	head := title + " "

	return palette.Bold(style.FgBase, head) +
		palette.Fg(style.Separator, strings.Repeat(style.SectionSeparator, max(0, width-ansi.StringWidth(head))))
}

// reveal scrolls the focused row into view when a key moved it, then keeps the offset in range.
func (v *ContextView) reveal(layout contextLayout) {
	if v.follow && v.Focus >= 0 && v.Focus < len(layout.rowLine) && layout.rowLine[v.Focus] >= 0 {
		line := layout.rowLine[v.Focus]

		switch {
		case line < v.offset:
			v.offset = line
		case line >= v.offset+v.view:
			v.offset = line - v.view + 1
		default:
		}
	}

	v.Scroll(0)
	v.follow = false
}

// visible is the rows in view, each with the scrollbar's cell.
func (v *ContextView) visible(palette style.Palette, layout contextLayout, text int) []string {
	bar := style.Scrollbar{Total: v.total, View: v.view, Offset: v.offset}.Cells(palette, false)
	parts := make([]string, 0, v.view)

	for i := range v.view {
		row := ""
		if v.offset+i < v.total {
			row = layout.lines[v.offset+i]
		}

		cell := " "
		if bar != nil {
			cell = bar[i]
		}

		parts = append(parts, strings.Repeat(" ", contextPad)+style.Scrollbar{}.Append(row, text, cell))
	}

	return parts
}

// hits names the category rows in view, so a click can tell which it landed on. The list's lines are contiguous.
func (v *ContextView) hits(layout contextLayout) *ListHit {
	if v.Preview || layout.tableTo <= layout.tableFrom {
		return nil
	}

	from, to := max(layout.tableFrom, v.offset), min(layout.tableTo, v.offset+v.view)
	if to <= from {
		return nil
	}

	ids := slices.Clone(layout.rowAt[from-layout.tableFrom : to-layout.tableFrom])

	return &ListHit{Top: frameTop + from - v.offset, Rows: ids, Selected: -1}
}

// frameTop is the lines above a dialog's body: the border and the title.
const frameTop = 2
