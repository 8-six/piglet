package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
)

// Page is one tab of /settings. File is the JSON file the fields live in, and Note is a line about where it is saved.
type Page struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Order int    `json:"order"`
	File  string `json:"file"`
	Note  string `json:"note,omitempty"`
	// Project is a workspace file whose keys win over File's: the page shows its value for them, marked, and still
	// writes File.
	Project string  `json:"project,omitempty"`
	Groups  []Group `json:"groups"`
}

// Group is a titled run of fields.
type Group struct {
	Title  string  `json:"title"`
	Fields []Field `json:"fields"`
}

// Sorted returns the pages by Order, keeping the given order between equal ones, without the pages that have no title
// or no file to write to.
func Sorted(pages []Page) []Page {
	kept := make([]Page, 0, len(pages))

	for _, p := range pages {
		if p.Title != "" && p.File != "" {
			kept = append(kept, p)
		}
	}

	slices.SortStableFunc(kept, func(a, b Page) int { return a.Order - b.Order })

	return kept
}

// Fields are the page's fields in order, without the group titles.
func (p Page) Fields() []Field {
	var out []Field

	for _, g := range p.Groups {
		out = append(out, g.Fields...)
	}

	return out
}

// ApplyField sets the field to v in the page's file; a value equal to the field's default clears the key.
func ApplyField(p Page, f Field, v any) error {
	doc := LoadDoc(p.File)

	if v != nil && f.equal(v, f.Default) {
		v = nil
	}

	doc.Set(f.Key, v)

	return WriteDoc(p.File, doc)
}

// Doc is a page's JSON file as nested maps. A missing or broken file is an empty one.
type Doc map[string]any

// LoadDoc reads the file at path.
func LoadDoc(path string) Doc {
	doc := Doc{}

	data, err := os.ReadFile(path) //nolint:gosec // the extension's own settings file
	if err == nil && json.Unmarshal(data, &doc) != nil {
		doc = Doc{}
	}

	return doc
}

// Get is the value at the dotted key.
func (d Doc) Get(key string) (any, bool) {
	var cur any = map[string]any(d)

	for part := range strings.SplitSeq(key, ".") {
		m, ok := cur.(map[string]any)
		if !ok {
			return nil, false
		}

		if cur, ok = m[part]; !ok {
			return nil, false
		}
	}

	return cur, true
}

// Set puts v at the dotted key, creating the maps on the way; a nil v deletes the key and the maps it leaves empty.
func (d Doc) Set(key string, v any) {
	parts := strings.Split(key, ".")

	if v == nil {
		deleteAt(d, parts)

		return
	}

	cur := map[string]any(d)

	for _, part := range parts[:len(parts)-1] {
		next, ok := cur[part].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[part] = next
		}

		cur = next
	}

	cur[parts[len(parts)-1]] = v
}

func deleteAt(m map[string]any, parts []string) {
	if len(parts) == 1 {
		delete(m, parts[0])

		return
	}

	child, ok := m[parts[0]].(map[string]any)
	if !ok {
		return
	}

	deleteAt(child, parts[1:])

	if len(child) == 0 {
		delete(m, parts[0])
	}
}

// WriteDoc replaces the file whole through a temporary file, so a reader never sees half of it.
func WriteDoc(path string, d Doc) error {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return fmt.Errorf("encode %s: %w", path, err)
	}

	err = os.MkdirAll(filepath.Dir(path), dirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}

	tmp := path + ".tmp"

	err = os.WriteFile(tmp, append(data, '\n'), fileMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = os.Rename(tmp, path)
	if err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}
