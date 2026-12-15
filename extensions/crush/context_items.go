package crush

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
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
// Files that no item names any more are removed. Items with no text get no file.
func storeItemTexts(dir string, c *contextFile) error {
	if c == nil || dir == "" {
		return nil
	}

	err := os.MkdirAll(dir, itemsDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", dir, err)
	}

	keep := map[string]bool{}

	for ci := range c.Categories {
		for ii := range c.Categories[ci].Preview {
			item := &c.Categories[ci].Preview[ii]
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
