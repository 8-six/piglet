package crushbase24

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// Dir is where the theme files and the index are written: <agentDir>/pig-crush/themes, which both this extension and
// the frontend can find without talking to each other.
func Dir(agentDir string) string {
	return filepath.Join(agentDir, "pig-crush", "themes")
}

// File modes and the name of the index the frontend reads.
const (
	dirMode  = 0o755
	fileMode = 0o644

	indexFile = "index.json"
)

// file is the theme as PiG's theme format wants it.
type file struct {
	Name       string            `json:"name"`
	Appearance string            `json:"appearance"`
	Colors     map[string]string `json:"colors"`
	Export     map[string]string `json:"export"`
}

// Write puts one JSON file per theme and the index into dir, touching only files whose content changed, and returns the
// theme file paths in picker order.
func Write(dir string, themes []Theme) ([]string, error) {
	err := os.MkdirAll(dir, dirMode) //nolint:gosec // the extension's own directory
	if err != nil {
		return nil, fmt.Errorf("create %s: %w", dir, err)
	}

	paths := make([]string, 0, len(themes))
	index := make(map[string]Entry, len(themes))

	for _, theme := range themes {
		appearance := "light"
		if theme.Dark {
			appearance = "dark"
		}

		data, err := json.MarshalIndent(file{theme.ID, appearance, theme.Colors, theme.Export}, "", "\t")
		if err != nil {
			return nil, fmt.Errorf("encode theme %s: %w", theme.ID, err)
		}

		target := filepath.Join(dir, theme.ID+".json")

		err = writeIfChanged(target, data)
		if err != nil {
			return nil, err
		}

		paths = append(paths, target)
		index[theme.ID] = Entry{Name: theme.Name, Author: shortAuthor(theme.Author), Dark: theme.Dark, Swatch: theme.Swatch}
	}

	data, err := json.Marshal(index)
	if err != nil {
		return nil, fmt.Errorf("encode the theme index: %w", err)
	}

	return paths, writeIfChanged(filepath.Join(dir, indexFile), data)
}

var parenthesised = regexp.MustCompile(`\s*\([^)]*\)`)

// shortAuthor is the author as the picker's narrow column wants it: links in parentheses are dropped, and a bare GitHub
// link becomes the owner's name.
func shortAuthor(author string) string {
	author = strings.TrimSpace(parenthesised.ReplaceAllString(author, ""))

	if rest, ok := strings.CutPrefix(author, "https://github.com/"); ok {
		owner, _, _ := strings.Cut(rest, "/")

		return owner
	}

	return author
}

func writeIfChanged(target string, data []byte) error {
	old, err := os.ReadFile(target) //nolint:gosec // a file this extension wrote
	if err == nil && string(old) == string(data) {
		return nil
	}

	tmp := target + ".tmp"

	err = os.WriteFile(tmp, data, fileMode) //nolint:gosec // the extension's own file
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = os.Rename(tmp, target) //nolint:gosec // the extension's own file
	if err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}

	return nil
}
