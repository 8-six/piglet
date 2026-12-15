package settings

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"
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

	return filepath.Join(agentDir, "pig-crush", "settings.json")
}

// Reader parses the file again only when its time or size changed. The zero value is ready.
type Reader struct {
	path    string
	modTime time.Time
	size    int64
	current Settings
	loaded  bool // a file was read since the path last had none
}

// Read returns the settings at path, the defaults when the file is missing or broken, and whether they differ from the
// previous call's.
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

	data, err := os.ReadFile(path) //nolint:gosec // pig-crush's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &next) // malformed input keeps the zero value
	}

	*r = Reader{path: path, modTime: info.ModTime(), size: info.Size(), current: next, loaded: true}

	return next, true
}

// Write replaces the file whole through a temporary file, so a reader never sees half of it.
func Write(path string, s Settings) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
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

// Load reads the file at path; a missing or broken file is the defaults.
func Load(path string) Settings {
	var s Settings

	data, err := os.ReadFile(path) //nolint:gosec // pig-crush's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &s) // malformed input keeps the zero value
	}

	return s
}
