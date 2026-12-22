package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/atomicfile"
)

const (
	fileMode = 0o600
	dirMode  = 0o750
)

// Path is the settings file under the agent directory; "" when the directory is unknown.
func Path(agentDir string) string {
	if agentDir == "" {
		return ""
	}

	return filepath.Join(agentDir, "piglin", "settings.json")
}

// Reader parses the file again only when its time or size changed. The zero value is ready.
type Reader struct {
	path    string
	modTime time.Time
	size    int64
	current Settings
	loaded  bool // a file was read since the path last had none
}

// Read returns the settings, defaults when missing or broken, and whether they changed.
func (r *Reader) Read(path string) (Settings, bool) {
	info, err := os.Stat(path)
	if path == "" || err != nil {
		had := r.loaded
		*r = Reader{path: path}

		return Settings{}, had
	}

	if r.path == path && r.modTime.Equal(info.ModTime()) && r.size == info.Size() {
		return r.current, false
	}

	var next Settings

	data, err := os.ReadFile(path) //nolint:gosec // piglin's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &next) // malformed input keeps the zero value
	}

	*r = Reader{path: path, modTime: info.ModTime(), size: info.Size(), current: next, loaded: true}

	return next, true
}

// Write replaces the file whole through a temporary file, so a reader never sees half of it.
func Write(path string, s Settings) error {
	err := atomicfile.CheckJSON(path)
	if err != nil {
		return err
	}

	data, err := encode(path, s)
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(path), dirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}

	return atomicfile.Write(path, append(data, '\n'), fileMode)
}

// encode is s as JSON, keeping the file's keys that [Settings] does not know.
func encode(path string, s Settings) ([]byte, error) {
	doc := LoadDoc(path)

	for field := range reflect.TypeFor[Settings]().Fields() {
		name, _, _ := strings.Cut(field.Tag.Get("json"), ",")
		delete(doc, name)
	}

	known, err := json.Marshal(s)
	if err != nil {
		return nil, err
	}

	err = json.Unmarshal(known, &doc)
	if err != nil {
		return nil, err
	}

	return json.MarshalIndent(doc, "", "  ")
}

// Load reads the file at path; a missing or broken file is the defaults.
func Load(path string) Settings {
	var s Settings

	data, err := os.ReadFile(path) //nolint:gosec // piglin's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &s) // malformed input keeps the zero value
	}

	return s
}

// PageReader loads files again only when their time or size changed. The zero value is ready.
type PageReader struct {
	seen map[string]seenFile
}

type seenFile struct {
	modTime time.Time
	size    int64
	doc     Doc
}

// Read is the document at path.
func (r *PageReader) Read(path string) Doc {
	info, err := os.Stat(path)
	if err != nil {
		delete(r.seen, path)

		return Doc{}
	}

	if s, ok := r.seen[path]; ok && s.modTime.Equal(info.ModTime()) && s.size == info.Size() {
		return s.doc
	}

	if r.seen == nil {
		r.seen = map[string]seenFile{}
	}

	doc := LoadDoc(path)
	r.seen[path] = seenFile{modTime: info.ModTime(), size: info.Size(), doc: doc}

	return doc
}
