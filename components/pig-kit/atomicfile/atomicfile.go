// Package atomicfile replaces files whole, so a reader never sees half of one and two writers never share a temporary.
package atomicfile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// Write replaces path with data. A symlink keeps pointing at the file that is replaced.
func Write(path string, data []byte, mode os.FileMode) error {
	target, err := filepath.EvalSymlinks(path)
	if err == nil {
		path = target
	}

	f, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+"-*.tmp")
	if err != nil {
		return fmt.Errorf("create a temporary file for %s: %w", path, err)
	}

	defer func() { _ = os.Remove(f.Name()) }() // gone after the rename

	_, err = f.Write(data)

	err = errors.Join(err, f.Chmod(mode), f.Close())
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	err = os.Rename(f.Name(), path)
	if err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}

// ErrBroken is a settings file that exists but is not a JSON object.
var ErrBroken = errors.New("the file has a syntax error; fix it before changing settings here")

// CheckJSON returns [ErrBroken] when path holds something other than a JSON object. A missing or empty file is fine.
func CheckJSON(path string) error {
	data, err := os.ReadFile(path) //nolint:gosec // a settings file the caller is about to replace
	if errors.Is(err, fs.ErrNotExist) || err == nil && len(data) == 0 {
		return nil
	}

	if err != nil {
		return fmt.Errorf("read %s: %w", path, err)
	}

	var doc map[string]json.RawMessage

	err = json.Unmarshal(data, &doc)
	if err != nil {
		return fmt.Errorf("%s: %w: %w", path, ErrBroken, err)
	}

	return nil
}
