package editor

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/truffle/frontend/style"
)

const (
	maxChipName = 15
	chipGap     = 1
)

// textIcon is Crush's icon for a text attachment.
const textIcon = style.TextIcon

var pasteMarker = regexp.MustCompile(`\[paste #(\d+)(?: (\+\d+ lines|\d+ chars))?\]`)

// Chips lists the attachments PiG shows in the editor text as paste markers, one label per marker.
func Chips(text string) []string {
	matches := pasteMarker.FindAllStringSubmatch(text, -1)
	labels := make([]string, 0, len(matches))

	for _, m := range matches {
		labels = append(labels, "paste #"+m[1])
	}

	return labels
}

// FitChips drops chips from the end until the row fits width, leaving room for an "N more…" hint.
func FitChips(labels []string, width int) (shown []string, more int) {
	used := 0

	for i, label := range labels {
		label = ansi.Truncate(label, maxChipName, style.Ellipsis)
		need := chipWidth(label) + chipGap

		if used+need > width || (i < len(labels)-1 && used+need+moreWidth(len(labels)-i-1) > width) {
			return shown, len(labels) - i
		}

		shown = append(shown, label)
		used += need
	}

	return shown, 0
}

func chipWidth(label string) int {
	return ansi.StringWidth(" " + textIcon + " " + label + " ")
}

func moreWidth(n int) int {
	return ansi.StringWidth(strconv.Itoa(n) + " more" + style.Ellipsis)
}

// ChipRow paints the chips above the text, or "" without chips.
func ChipRow(palette style.Palette, labels []string, width int) string {
	shown, more := FitChips(labels, width)
	row := &strings.Builder{}

	for _, label := range shown {
		chip := " " + textIcon + " " + label + " "
		// Writes to a [strings.Builder] cannot fail.
		_, _ = row.WriteString(palette.Bg(style.Chip, palette.Fg(style.OnPrimary, chip)) + " ")
	}

	if more > 0 {
		_, _ = row.WriteString(palette.Fg(style.FgSubtle, strconv.Itoa(more)+" more"+style.Ellipsis))
	}

	return row.String()
}

// TextRow is how many rows above the first text row the editor draws: one for the attachment chip row.
func TextRow(text string) int {
	n := 0

	if len(Chips(text)) > 0 {
		return n + 1
	}

	return n
}

// imageIcon is the glyph of an image block, next to the text attachment's icon.
const imageIcon = style.ImageIcon

// imagePath is the file PiG writes for an image pasted from the clipboard and inserts into the text as its path.
var imagePath = regexp.MustCompile(`(?:/(?:[^\s/]+/)*)?pi-clipboard-[0-9a-fA-F-]{36}\.(?:png|jpe?g|gif|webp)`)

// Block is a pasted image's path in the editor text.
type Block struct {
	// From and To are the path's UTF-16 range in the text.
	From, To int
	// RuneFrom and RuneTo are the same range in runes.
	RuneFrom, RuneTo int
	// N counts the blocks of the text from 1.
	N int
	// Path is the file path.
	Path string
}

// Label is the text shown for the block, padded as an attachment chip is.
func (b Block) Label() string { return " " + imageIcon + " image #" + strconv.Itoa(b.N) + " " }

// Width is the cells of Label.
func (b Block) Width() int { return ansi.StringWidth(b.Label()) }

// Token is the label as one word, with no breaking space, for text that passes through a wrapping renderer.
func (b Block) Token() string { return imageIcon + " image #" + strconv.Itoa(b.N) }

// Blocks finds the image paths in text, in order.
func Blocks(text string) []Block {
	found := imagePath.FindAllStringIndex(text, -1)
	blocks := make([]Block, 0, len(found))

	for i, m := range found {
		before := text[:m[0]]
		path := text[m[0]:m[1]]
		from := utf8.RuneCountInString(before)

		blocks = append(blocks, Block{
			From: len(utf16Units(before)), To: len(utf16Units(before + path)),
			RuneFrom: from, RuneTo: from + utf8.RuneCountInString(path), N: i + 1, Path: path,
		})
	}

	return blocks
}

// snap moves a rune offset that falls inside a block to the block's start (dir < 0) or end (dir >= 0).
func snap(blocks []Block, at, dir int) int {
	for _, b := range blocks {
		if at > b.RuneFrom && at < b.RuneTo {
			if dir < 0 {
				return b.RuneFrom
			}

			return b.RuneTo
		}
	}

	return at
}

// BlockAtCell is the image block drawn at a cell of the editor's text rows: row counts from the first text row, col
// from the first cell after the prompt. Rows that scroll out of view are accounted for.
func BlockAtCell(text string, cursor, width, row, col int) (Block, bool) {
	lay := WrapBlocks(text, cursor, width)
	top, _ := window(len(lay.Rows), lay.CursorRow, MaxTextRows)

	row += top
	if row < 0 || row >= len(lay.Atoms) {
		return Block{}, false
	}

	at := 0

	for _, a := range lay.Atoms[row] {
		cells := ansi.StringWidth(a.Text)
		if a.Block != nil && col >= at && col < at+cells {
			return *a.Block, true
		}

		at += cells
	}

	return Block{}, false
}

// ReplaceBlocks swaps each image path of text for the string label returns, numbering the blocks from 1.
func ReplaceBlocks(text string, label func(Block) string) string {
	n := 0

	return imagePath.ReplaceAllStringFunc(text, func(path string) string {
		n++

		return label(Block{N: n, Path: path})
	})
}

//nolint:gochecknoglobals // Crush's fixed placeholder texts
var (
	readyPlaceholders   = []string{"Ready!", "Ready...", "Ready?", "Ready for instructions"}
	workingPlaceholders = []string{"Working!", "Working...", "Processing...", "Thinking..."}
)

// Placeholder is the hint shown while the editor is empty; pick selects one of Crush's texts and stays fixed per run.
func Placeholder(state State, pick int) string {
	texts := readyPlaceholders
	if state == Working {
		texts = workingPlaceholders
	}

	return texts[pick%len(texts)]
}

// startingPlaceholder replaces the ready placeholder while PiG's input loop is not yet taking input.
const startingPlaceholder = "Starting..."
