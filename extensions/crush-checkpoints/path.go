package crushcheckpoints

import (
	"path/filepath"
	"strings"
)

// relPath is p relative to cwd when it lies inside it, else p.
func relPath(cwd, p string) string {
	r, err := filepath.Rel(cwd, p)
	if err != nil || r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) {
		return p
	}

	return r
}
