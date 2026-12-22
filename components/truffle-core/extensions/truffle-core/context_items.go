package trufflecore

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/8-six/truffle/extensions/pig-kit/rowtext"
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

// The live file's "context" object feeds the frontend's Context overlay (frontend/contextview.Data reads it).
const (
	previewItems = 5   // previews per category
	previewChars = 400 // characters of one excerpt
	childLimit   = 8   // sub-rows per category

	// defaultReserve is PiG's compaction reserve, the room it keeps free before it compacts.
	defaultReserve = 16384

	roleUser       = "user"
	roleToolResult = "toolResult"
)

// Modes of the item texts: private to the user, like the session files they come from.
const (
	itemsDirMode  = 0o700
	itemsFileMode = 0o600
)

// itemsDir is the folder of a live file's item texts: the live file's path with ".items" for ".json".
func itemsDir(livePath string) string {
	return strings.TrimSuffix(livePath, filepath.Ext(livePath)) + ".items"
}

// storeItemTexts saves the whole text of every preview item of c in dir, once, in a file named by a hash of the text,
// and points the item's Path at it, so the Context overlay can show an item in full without the live file carrying it.
func storeItemTexts(dir string, c *contextFile) error {
	if c == nil || dir == "" {
		return nil
	}

	err := os.MkdirAll(dir, itemsDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	keep := map[string]bool{}

	for _, preview := range previews(c) {
		for i := range preview {
			item := &preview[i]
			if item.text == "" {
				continue
			}

			name := itemFileName(item.text)
			keep[name] = true
			item.Path = filepath.Join(dir, name)

			err = writeItem(item.Path, item.text)
			if err != nil {
				return err
			}
		}
	}

	return pruneItems(dir, keep)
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

// itemFileName names a text by the first 16 bytes of its SHA-256.
func itemFileName(text string) string {
	sum := sha256.Sum256([]byte(text))

	return hex.EncodeToString(sum[:16]) + ".txt"
}

// writeItem writes text to path unless a file is already there: the name is the text's hash, so it holds the same.
func writeItem(path, text string) error {
	_, err := os.Stat(path)
	if err == nil {
		return nil
	}

	tmp := path + ".tmp"

	err = os.WriteFile(tmp, []byte(text), itemsFileMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", filepath.Base(path), err)
	}

	err = os.Rename(tmp, path)
	if err != nil {
		_ = os.Remove(tmp) // best-effort cleanup; the file may already be gone

		return fmt.Errorf("place %s: %w", filepath.Base(path), err)
	}

	return nil
}

// pruneItems removes the files of dir that keep does not name.
func pruneItems(dir string, keep map[string]bool) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("list %s: %w", dir, err)
	}

	for _, e := range entries {
		if e.IsDir() || keep[e.Name()] {
			continue
		}

		err = os.Remove(filepath.Join(dir, e.Name()))
		if err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("remove %s: %w", e.Name(), err)
		}
	}

	return nil
}
