package dialog

import (
	"slices"
	"strconv"
	"strings"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

const (
	// MaxWidth is the widest standard dialog, border included.
	MaxWidth = 76
	// MaxHeight is the tallest standard dialog, border included, on a terminal where that is more than half of the rows.
	MaxHeight = 20

	// BorderCells is the cells the frame's border takes across or down: one on each side.
	BorderCells = 2

	frameInset = 4 // cells a dialog keeps free on both sides of its area

	halves   = 2 // centring divides the free room by this
	padCells = 2 // one cell of padding on each side of a title, row or help line
)

// Area is the column dialogs draw in: its left cell X, its width W, and the terminal rows Rows they centre against.
// Full marks a terminal so short that a dialog takes all of it.
type Area struct {
	X, W, Rows int
	Full       bool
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

// Render draws f in a frame width cells wide, border included, and returns its rows.
func Render(palette style.Palette, width int, f Frame) []string {
	inner := max(0, width-BorderCells)

	var body []string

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

		body = append(body, strings.Split(f.Help, "\n")...)
	}

	return mixFrame(palette, f, body, inner)
}

// PadTo pads row to exactly width cells, or cuts it with an ellipsis.
func PadTo(row string, width int) string {
	if w := ansi.StringWidth(row); w > width {
		return ansi.Truncate(row, width, style.Ellipsis)
	} else if w < width {
		return row + strings.Repeat(" ", width-w)
	}

	return row
}

// Place positions a w x h block in area at one of Pi's anchors, centered by default.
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
	// Tabs are the row and cell range of each tab label, for clicks.
	TabRow int
	Tabs   [][2]int
	// Node is the extension overlay that takes clicks and the wheel, "" otherwise.
	Node string
	// Source maps wrapped rows to the component's rows, nil when unchanged.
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

// FrameTop is the rows above a titled frame's body: the top border, which holds the title, and a blank row.
const FrameTop = 2

// viewerChrome is the rows around a viewer's body: the frame's top, then a blank row, the help line and bottom border.
const viewerChrome = FrameTop + 3

// Size is a viewer's size: 80% of area's height at the shared width, or all of the rows of a full area.
func Size(area Area) (width, height int) {
	width = frameWidth(area)
	if area.Full {
		return width, area.Rows
	}

	height = max(min(area.Rows, viewerChrome+1), area.Rows*viewerShare/percent)

	return width, height
}

// frameWidth is the shared overlay width: min(76, pane-4) cells, border included, never negative.
func frameWidth(area Area) int { return capWidth(area, MaxWidth) }

// capWidth is most, or what fits in area: a full area gives its whole width.
func capWidth(area Area, most int) int {
	if area.Full {
		return max(0, min(most, area.W))
	}

	return max(0, min(most, area.W-frameInset))
}

// FitView is how many rows of a body the screen shows.
func FitView(total, height int) int { return max(1, min(total, height-viewerChrome)) }

// ScrollInfo is the "NN%" of a scrolled overlay, "" when all fits.
func ScrollInfo(palette style.Palette, offset, view, total int) string {
	if total <= view {
		return ""
	}

	return palette.Fg(style.FgMostSubtle, strconv.Itoa((offset+view)*percent/total)+"%")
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

// Docked frames an extension component at the editor's width.
func Docked(palette style.Palette, o fe.Overlay, width int) Block {
	width = max(BorderCells, width)
	lines, source := framed(palette, o.Lines, width)

	return Block{Lines: lines, Source: source}
}

// framed frames extension lines, lifting a short first title into the border.
func framed(palette style.Palette, lines []string, width int) ([]string, []int) {
	title, body, lifted := liftTitle(lines)
	body = slices.Clone(body)

	for i, row := range body {
		body[i] = palette.Reband(row)
	}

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
	if len(lines) < liftedRows {
		return "", lines, false
	}

	head := strings.TrimSpace(ansi.Strip(lines[0]))
	if head == "" || ansi.StringWidth(head) > maxLiftedTitle || strings.TrimSpace(ansi.Strip(lines[1])) != "" {
		return "", lines, false
	}

	return head, lines[liftedRows:], true
}

// componentFill is the diagonal a component's title row may end in, which gives way first when the row does not fit.
const componentFill = "╱"

// Fit wraps component lines wider than the frame. source keeps clicks on the right row, nil when unchanged.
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
		case strings.HasSuffix(plain, componentFill):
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
