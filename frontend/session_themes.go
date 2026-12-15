// Decorates PiG's theme picker with what the crush-base24 extension knows about its themes: the scheme's own name and
// author, a swatch of its colours, and an order that keeps PiG's built-in themes first.

package frontend

import (
	"cmp"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"

	fe "github.com/Pi-in-Go/PiG/extensions/sdk/frontend"
)

// Ranks of the picker's groups, in the order they show.
const (
	themeRankAutomatic = iota
	themeRankBuiltin
	themeRankScheme
)

// themeEntry is the index file's record of one theme; the extension writes it.
type themeEntry struct {
	Name   string   `json:"name"`
	Author string   `json:"author"`
	Dark   bool     `json:"dark"`
	Swatch []string `json:"swatch"` // "#rrggbb"
}

// themePath is the index file under the agent directory; "" when the directory is unknown.
func themePath(agentDir string) string {
	if agentDir == "" {
		return ""
	}

	return filepath.Join(agentDir, "pig-crush", "themes", "index.json")
}

// themeIndex reads the index file again only when its time or size changed. The zero value is ready.
type themeIndex struct {
	path    string
	modTime time.Time
	size    int64
	entries map[string]themeEntry
}

// Read returns the entries by theme id; none when the file is missing or broken.
func (i *themeIndex) Read(path string) map[string]themeEntry {
	info, err := os.Stat(path)
	if path == "" || err != nil {
		*i = themeIndex{path: path}

		return nil
	}

	if i.path == path && i.modTime.Equal(info.ModTime()) && i.size == info.Size() {
		return i.entries
	}

	var entries map[string]themeEntry

	data, err := os.ReadFile(path) //nolint:gosec // the extension's own file
	if err == nil {
		_ = json.Unmarshal(data, &entries) // malformed input keeps the zero value
	}

	*i = themeIndex{path: path, modTime: info.ModTime(), size: info.Size(), entries: entries}

	return entries
}

// themeArrange turns a selector of themes into the picker pig-crush shows: the extension's themes carry the scheme's
// name and author, and come after the other entries (automatic, dark, light), sorted by name. A selector that holds
// none of the extension's themes comes back as it was.
func themeArrange(sel fe.Selector, entries map[string]themeEntry) fe.Selector {
	known := func(item fe.SelectorItem) bool {
		_, ok := entries[item.ID]

		return ok
	}

	if !slices.ContainsFunc(sel.Items, known) {
		return sel
	}

	items := slices.Clone(sel.Items)

	for n, item := range items {
		if entry, ok := entries[item.ID]; ok {
			items[n].Label = cmp.Or(entry.Name, item.Label)
			items[n].Detail = entry.Author
		}
	}

	rank := func(item fe.SelectorItem) int {
		switch _, ok := entries[item.ID]; {
		case ok:
			return themeRankScheme
		case strings.EqualFold(item.Label, "automatic"):
			return themeRankAutomatic
		default:
			return themeRankBuiltin
		}
	}

	slices.SortStableFunc(items, func(a, b fe.SelectorItem) int {
		if ra, rb := rank(a), rank(b); ra != rb {
			return cmp.Compare(ra, rb)
		}

		if rank(a) == themeRankScheme {
			return strings.Compare(strings.ToLower(a.Label), strings.ToLower(b.Label))
		}

		return 0
	})

	sel.Items = items

	return sel
}
