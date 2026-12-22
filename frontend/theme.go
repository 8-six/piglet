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

	"github.com/8-six/truffle/frontend/style"
)

// themePicker arranges a theme selector as the base24 package describes its themes, and gives the
// modal the swatches to draw; any other selector comes back as it was.
func (s *session) themePicker(n fe.Selector) fe.Selector {
	entries := s.live.themeEntries(s.env.Getenv)
	n = themeArrange(n, entries)
	s.modal.Swatches = nil

	if !s.live.cfg.ShowSwatches() {
		return n
	}

	for _, item := range n.Items {
		if entry, ok := entries[item.ID]; ok && len(entry.Swatch) > 0 {
			if s.modal.Swatches == nil {
				s.modal.Swatches = map[string]string{}
			}

			s.modal.Swatches[item.ID] = style.Swatch(entry.Swatch)
		}
	}

	return n
}

// themeName is the scheme's name for a Base24 theme id, and any other value as it is.
func (s *session) themeName(value string) string {
	if entry, ok := s.live.themeEntries(s.env.Getenv)[value]; ok && entry.Name != "" {
		return entry.Name
	}

	return value
}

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

	return filepath.Join(agentDir, "pig-base24", "themes", "index.json")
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

// themeArrange turns a selector of themes into the picker truffle shows: the extension's themes carry the scheme's
// name and author, and come after the other entries (automatic, dark, light), sorted by name.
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
