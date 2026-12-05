package editor

import (
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"
)

// imageIcon is the glyph of an image block, next to the text attachment's icon.
const imageIcon = "▣"

// imagePath is the file PiG writes for an image pasted from the clipboard and inserts into the text as its path.
var imagePath = regexp.MustCompile(`(?:/(?:[^\s/]+/)*)?pi-clipboard-[0-9a-fA-F-]{36}\.(?:png|jpe?g|gif|webp)`)

// Block is a pasted image's path in the editor text. The text keeps the real path; the display shows Label in its
// place and every edit treats the path as one cell.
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

func utf16Units(s string) []uint16 { return units16([]rune(s)) }

// BlockAt is the block that contains the UTF-16 offset, counting its start and not its end.
func BlockAt(blocks []Block, offset int) (Block, bool) {
	for _, b := range blocks {
		if offset >= b.From && offset < b.To {
			return b, true
		}
	}

	return Block{}, false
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
	lay := WrapBlocks(text, cursor, width-PromptWidth)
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

// TextRow is how many rows above the first text row the editor draws: one for the attachment chip row.
func TextRow(text string) int {
	if len(Chips(text)) > 0 {
		return 1
	}

	return 0
}

// Token is the label as one word, with no breaking space, for text that passes through a wrapping renderer.
func (b Block) Token() string { return imageIcon + " image #" + strconv.Itoa(b.N) }

// ReplaceBlocks swaps each image path of text for the string label returns, numbering the blocks from 1.
func ReplaceBlocks(text string, label func(Block) string) string {
	n := 0

	return imagePath.ReplaceAllStringFunc(text, func(path string) string {
		n++

		return label(Block{N: n, Path: path})
	})
}
