package pigbase24

import (
	"cmp"
	"embed"
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"
)

// Dir is where the theme files and the index are written: <agent dir>/pig-base24/themes, which both this extension and
// the frontend can find without talking to each other.
func Dir(agentDir string) string {
	return filepath.Join(agentDir, "pig-base24", "themes")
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
	err := os.MkdirAll(dir, dirMode)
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

	err = os.WriteFile(tmp, data, fileMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = os.Rename(tmp, target)
	if err != nil {
		return fmt.Errorf("replace %s: %w", target, err)
	}

	return nil
}

// Theme is one scheme as a PiG theme.
type Theme struct {
	ID     string
	Name   string
	Author string
	Dark   bool
	Colors map[string]string
	Export map[string]string
	// Swatch is base08 to base0F as "#rrggbb".
	Swatch []string
}

// Entry is what the index file says about a theme: what the frontend shows in the theme picker.
type Entry struct {
	Name   string   `json:"name"`
	Author string   `json:"author"`
	Dark   bool     `json:"dark"`
	Swatch []string `json:"swatch"`
}

//go:embed schemes/*.yaml
var schemes embed.FS

// Themes parses every embedded scheme, sorted by name. A scheme that does not parse is skipped and reported.
func Themes() ([]Theme, []error) {
	files, err := schemes.ReadDir("schemes")
	if err != nil {
		return nil, []error{fmt.Errorf("read embedded schemes: %w", err)}
	}

	var (
		themes []Theme
		errs   []error
	)

	for _, file := range files {
		stem := strings.TrimSuffix(file.Name(), path.Ext(file.Name()))

		data, err := schemes.ReadFile("schemes/" + file.Name())
		if err != nil {
			errs = append(errs, fmt.Errorf("read scheme %s: %w", stem, err))

			continue
		}

		var raw scheme

		err = yaml.Unmarshal(data, &raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("parse scheme %s: %w", stem, err))

			continue
		}

		theme, err := build(stem, raw)
		if err != nil {
			errs = append(errs, fmt.Errorf("scheme %s: %w", stem, err))

			continue
		}

		themes = append(themes, theme)
	}

	slices.SortFunc(themes, func(a, b Theme) int {
		return cmp.Or(strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)), strings.Compare(a.ID, b.ID))
	})

	return themes, errs
}
