package crushcheckpoints

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// File names: the global one sits in <agent dir>/pig-crush/, the project one in <workspace>/.pi/.
const (
	globalFile  = "checkpoints.json"
	projectFile = "crush-checkpoints.json"
)

// config are the options, with the files merged over [defaultConfig].
type config struct {
	// Enabled turns checkpoints on. A workspace may turn it on or off.
	Enabled bool
	// Tools are the tools whose changes are kept; their calls must name the file in input.path or input.file_path. Only
	// the global file sets it, since a workspace must not widen what an extension snapshots.
	Tools []string
}

// defaultConfig are the settings without a file.
func defaultConfig() config { return config{Enabled: true, Tools: []string{"edit", "write"}} }

// globalPath is the global file under agentDir, the file the /settings page edits.
func globalPath(agentDir string) string { return filepath.Join(agentDir, "pig-crush", globalFile) }

// projectPath is the workspace's file under cwd.
func projectPath(cwd string) string { return filepath.Join(cwd, ".pi", projectFile) }

// loadConfig reads the global file, then the workspace's. A broken file is reported in the joined error and skipped.
func loadConfig(agentDir, cwd string) (config, error) {
	s := defaultConfig()

	var errs []error

	if agentDir != "" {
		f, err := readConfigFile(globalPath(agentDir))
		errs = append(errs, err)

		if f.Tools != nil {
			s.Tools = f.Tools
		}

		s.Enabled = f.enabled(s.Enabled)
	}

	if cwd != "" {
		f, err := readConfigFile(projectPath(cwd))
		errs = append(errs, err)

		s.Enabled = f.enabled(s.Enabled)
	}

	return s, errors.Join(errs...)
}

// configFile is a settings file as written: a key the file leaves out is nil and changes nothing.
type configFile struct {
	Enabled *bool    `json:"enabled"`
	Tools   []string `json:"tools"`
}

// enabled is the file's setting, or def when the file leaves it out.
func (f configFile) enabled(def bool) bool {
	if f.Enabled == nil {
		return def
	}

	return *f.Enabled
}

// readConfigFile decodes the file at path; a missing or broken file reads as one that sets nothing.
func readConfigFile(path string) (configFile, error) {
	data, err := os.ReadFile(path) //nolint:gosec // the settings files
	if errors.Is(err, fs.ErrNotExist) {
		return configFile{}, nil
	}

	if err != nil {
		return configFile{}, fmt.Errorf("read %s: %w", path, err)
	}

	var f configFile

	err = json.Unmarshal(data, &f)
	if err != nil {
		return configFile{}, fmt.Errorf("decode %s: %w", path, err)
	}

	return f, nil
}
