package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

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
