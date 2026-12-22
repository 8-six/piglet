package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strings"
	"sync"

	"github.com/8-six/piglin/extensions/pig-kit/atomicfile"
)

// source rereads the settings files when they change.
type source struct {
	mu     sync.Mutex // guards every field
	paths  []string
	stamp  string
	cur    Settings
	loaded bool
	diags  diagnostics
}

// stampOf identifies the files' state: each path with its modification time and size.
func stampOf(paths []string) string {
	var stamp strings.Builder

	for _, p := range paths {
		info, err := os.Stat(p)
		if err == nil {
			fmt.Fprintf(&stamp, "%s|%d|%d;", p, info.ModTime().UnixNano(), info.Size())
		}
	}

	return stamp.String()
}

// Set writes one key in the first settings file (the global prune.json when there is an agent directory).
func (r *source) Set(key, value string) error {
	def, ok := settingFields[key]
	if !ok {
		return fmt.Errorf("%w %q", ErrUnknownSetting, key)
	}

	val, err := parseSettingValue(def, value)
	if err != nil {
		return fmt.Errorf("%s: %w", key, err)
	}

	path := r.writePath()
	if path == "" {
		return errNoSettingsFile
	}

	err = atomicfile.CheckJSON(path)
	if err != nil {
		return err
	}

	doc := Doc{}

	data, readErr := os.ReadFile(path) //nolint:gosec // the extension's own settings file
	if readErr == nil {
		_ = json.Unmarshal(data, &doc) // checked above
	}

	setDoc(doc, strings.Split(key, "."), val)

	err = writeDoc(path, doc)
	if err != nil {
		return err
	}

	r.mu.Lock()
	r.refreshLocked()
	r.mu.Unlock()

	return nil
}

// use points the source at paths and reads them now.
func (r *source) use(paths []string) {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.paths, r.stamp = paths, ""
	r.refreshLocked()
}

// reload rereads the files now, even when their stamps did not change.
func (r *source) reload() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.refreshLocked()

	return r.diags.err()
}

// get is the current settings, read again when a file changed.
func (r *source) get() Settings {
	r.mu.Lock()
	defer r.mu.Unlock()

	if !r.loaded {
		r.cur = Defaults()
		r.loaded = true

		return r.cur
	}

	if r.paths != nil && stampOf(r.paths) != r.stamp {
		r.refreshLocked()
	}

	return r.cur
}

func (r *source) refreshLocked() {
	r.stamp = stampOf(r.paths)
	r.cur, r.diags = loadDetailed(r.paths...)
	r.loaded = true
}

func (r *source) failure() error {
	r.mu.Lock()
	defer r.mu.Unlock()

	return r.diags.err()
}

func (r *source) errors() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.diags.texts)
}

func (r *source) unknownKeys() []string {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.diags.unknown)
}

func (r *source) writePath() string {
	r.mu.Lock()
	defer r.mu.Unlock()

	if len(r.paths) == 0 {
		return ""
	}

	return r.paths[0]
}
