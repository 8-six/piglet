package editor

import (
	"regexp"
	"strconv"
	"unicode/utf8"

	"github.com/charmbracelet/x/ansi"

	"github.com/8-six/piglin/frontend/style"
)

// pasteMarker is what PiG writes in the text for a long paste.
var pasteMarker = regexp.MustCompile(`\[paste #(\d+)(?: (\+\d+ lines|\d+ chars))?\]`)

// imageIcon is the glyph of an image block.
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

// BlockAtCell is the image block at a cell of the editor.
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

// readyPlaceholders are Crush's texts.
//
//nolint:gochecknoglobals // a fixed list
var readyPlaceholders = []string{"Ready!", "Ready...", "Ready?", "Ready for instructions"}

// workingPlaceholder says what the editor is for meanwhile. The chat shows that the agent works.
const workingPlaceholder = "Send a message while it works"

// Placeholder is the hint shown while the editor is empty; pick selects one of the ready texts and stays fixed per run.
func Placeholder(state State, pick int) string {
	if state == Working {
		return workingPlaceholder
	}

	return readyPlaceholders[pick%len(readyPlaceholders)]
}

// startingPlaceholder replaces the ready placeholder while PiG's input loop is not yet taking input.
const startingPlaceholder = "Starting..."
