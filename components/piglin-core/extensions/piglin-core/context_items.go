package piglincore

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode/utf8"

	"github.com/8-six/piglin/extensions/pig-kit/rowtext"
)

// contextPreview takes the biggest items overall or only those of one tool, from largest to smallest.
func contextPreview(items []item, label string, scaled func(int) int) []contextItem {
	var result []contextItem

	for _, it := range items {
		if label != "" && it.title != label {
			continue
		}

		result = append(result, contextItem{
			Title: it.title, Tokens: scaled(it.tokens), Excerpt: excerpt(it.text), text: it.text,
		})

		if len(result) == previewItems {
			break
		}
	}

	return result
}

// excerpt is the start of text, cut on a character boundary.
func excerpt(text string) string {
	text = strings.TrimSpace(text)
	if len(text) <= previewChars {
		return text
	}

	cut := previewChars
	for cut > 0 && !utf8.RuneStart(text[cut]) {
		cut--
	}

	return text[:cut] + rowtext.GlyphEllipsis
}

// The live state's "context" object feeds the frontend's Context overlay (frontend/contextview.Data reads it).
const (
	previewItems = 5   // previews per category
	previewChars = 400 // characters of one excerpt
	childLimit   = 8   // sub-rows per category

	// defaultReserve is PiG's compaction reserve, the room it keeps free before it compacts.
	defaultReserve = 16384

	roleUser       = "user"
	roleToolResult = "toolResult"
)

// itemTexts is the text of each previewed item by its id, which it sets on the item.
func itemTexts(c *contextFile) map[string]string {
	texts := map[string]string{}

	for _, preview := range previews(c) {
		for i := range preview {
			if item := &preview[i]; item.text != "" {
				item.TextID = textID(item.text)
				texts[item.TextID] = item.text
			}
		}
	}

	return texts
}

// previews lists the preview of every category of c and of each category's children; they share their items with c.
func previews(c *contextFile) [][]contextItem {
	var out [][]contextItem

	for _, cat := range c.Categories {
		out = append(out, cat.Preview)

		for _, child := range cat.Children {
			out = append(out, child.Preview)
		}
	}

	return out
}

// textID names a text by the first 16 bytes of its SHA-256, so an id never stands for another text.
func textID(text string) string {
	sum := sha256.Sum256([]byte(text))

	return hex.EncodeToString(sum[:16])
}
