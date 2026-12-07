package skills

import (
	"errors"
	"fmt"
	"io"
	"os"
)

const maxBytes = 1 << 20

var errNoPath = errors.New("the skill has no file path")

// Read returns the text of the SKILL.md at path, at most a mebibyte of it.
func Read(path string) (string, error) {
	if path == "" {
		return "", errNoPath
	}

	file, err := os.Open(path) //nolint:gosec // the path PiG gave the crush extension
	if err != nil {
		return "", fmt.Errorf("read skill: %w", err)
	}
	defer func() { _ = file.Close() }()

	data, err := io.ReadAll(io.LimitReader(file, maxBytes))
	if err != nil {
		return "", fmt.Errorf("read skill %s: %w", path, err)
	}

	return string(data), nil
}
