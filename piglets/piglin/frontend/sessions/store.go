package sessions

import (
	"os"
	"path/filepath"
	"strings"
)

// ListAll returns the sessions of every folder in the store that holds dir, newest first. A dir that is not one of
// PiG's own folders, such as a custom session directory, is listed alone.
func (r *Reader) ListAll(dir, currentPath string) []Row {
	if r.cache == nil {
		r.cache = map[string]cached{}
	}

	dirs := []string{dir}

	if inStore(dir) {
		entries, err := os.ReadDir(filepath.Dir(dir))
		if err == nil {
			dirs = dirs[:0]
		}

		for _, entry := range entries {
			if entry.IsDir() && inStore(entry.Name()) {
				dirs = append(dirs, filepath.Join(filepath.Dir(dir), entry.Name()))
			}
		}
	}

	var rows []Row

	for _, d := range dirs {
		found, _ := r.scan(d)
		rows = append(rows, found...)
	}

	sortRows(rows)

	return markCurrent(rows, currentPath)
}

// inStore reports whether dir is named as PiG names a workspace's session folder: "--home-me-project--".
func inStore(dir string) bool {
	name := filepath.Base(dir)

	return strings.HasPrefix(name, "--") && strings.HasSuffix(name, "--")
}
