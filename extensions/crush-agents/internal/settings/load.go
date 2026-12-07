package settings

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"

	"github.com/8-six/pig-crush/extensions/crush-agents/internal/permission"
)

// GlobalPath is the global file under agentDir, the file the /settings page edits.
func GlobalPath(agentDir string) string { return filepath.Join(agentDir, "pig-crush", GlobalFile) }

// Paths returns the global and project settings paths.
func Paths(agentDir, cwd string) []string {
	var paths []string

	if agentDir != "" {
		paths = append(paths, GlobalPath(agentDir))
	}

	if cwd != "" {
		paths = append(paths, ProjectPath(cwd))
	}

	return paths
}

// Load merges the defaults with each existing file in order. A missing file is skipped; a broken one is an error that
// names it, and the settings read so far are still returned.
func Load(paths ...string) (Settings, error) {
	s := Defaults()

	var errs []error

	for _, path := range paths {
		data, err := os.ReadFile(path) //nolint:gosec // callers select the settings files to merge
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}

		if err != nil {
			errs = append(errs, err)

			continue
		}

		err = merge(&s, data, path)
		if err != nil {
			errs = append(errs, err)
		}
	}

	return s, errors.Join(errs...)
}

// merge applies one file. JSON is YAML, so one parser reads both and keeps the order of permission rules.
func merge(s *Settings, data []byte, source string) error {
	var doc yaml.Node

	err := yaml.Unmarshal(data, &doc)
	if err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}

	if len(doc.Content) == 0 {
		return nil
	}

	root := doc.Content[0]

	err = root.Decode(s)
	if err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}

	var raw struct {
		Permission yaml.Node `yaml:"permission"`
	}

	err = root.Decode(&raw)
	if err != nil {
		return fmt.Errorf("%s: %w", source, err)
	}

	policy, err := permission.FromNode(&raw.Permission, source)
	if err != nil {
		return err
	}

	s.Permission = s.Permission.Then(policy)

	return nil
}

// ProjectPath is the settings file of the workspace at cwd, whose values win over the global file's.
func ProjectPath(cwd string) string { return filepath.Join(cwd, ".pi", ProjectFile) }
