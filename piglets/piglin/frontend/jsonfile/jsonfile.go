// Package jsonfile follows a JSON file that another part of the program rewrites.
package jsonfile

import (
	"encoding/json"
	"os"
	"time"
)

// Reader parses a file into a T again only when its time or size changed. The zero value is ready.
type Reader[T any] struct {
	path    string
	modTime time.Time
	size    int64
	value   T
	loaded  bool // a file was read since the path last had none
}

// Read returns the value at path, the zero T when missing or broken, and whether the file changed since the last call.
//
//nolint:ireturn // T is the caller's own type
func (r *Reader[T]) Read(path string) (T, bool) {
	var next T

	info, err := os.Stat(path)
	if path == "" || err != nil {
		had := r.loaded
		*r = Reader[T]{path: path}

		return next, had
	}

	if r.path == path && r.modTime.Equal(info.ModTime()) && r.size == info.Size() {
		return r.value, false
	}

	data, err := os.ReadFile(path) //nolint:gosec // a file of piglin's own, or a test's fixture
	if err == nil {
		_ = json.Unmarshal(data, &next) // malformed input keeps the zero value
	}

	*r = Reader[T]{path: path, modTime: info.ModTime(), size: info.Size(), value: next, loaded: true}

	return next, true
}
