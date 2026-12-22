// Package settings reads the bash extension's global and project settings.
package settings

import (
	"encoding/json"
	"os"
	"path/filepath"
)

// Values controls command promotion, notifications and retained jobs.
type Values struct {
	ForegroundTimeout int  `json:"foregroundTimeout"`
	NotifyTurn        bool `json:"notifyTurn"`
	KeepFinished      int  `json:"keepFinished"`
}

const (
	defaultTimeout = 45
	defaultKeep    = 20
	maxTimeout     = 300
	maxKeep        = 200
)

// Defaults returns the settings used when no file supplies a value.
func Defaults() Values {
	return Values{ForegroundTimeout: defaultTimeout, NotifyTurn: true, KeepFinished: defaultKeep}
}

// GlobalPath returns the settings page's file.
func GlobalPath(dir string) string { return filepath.Join(dir, "pig-background", "bash.json") }

// Load reads the global file and permits the project file only to lower the timeout.
func Load(dir, cwd string) Values {
	v := Defaults()

	data, err := os.ReadFile(GlobalPath(dir))
	if err == nil {
		_ = json.Unmarshal(data, &v) // malformed input keeps the zero value
	}

	v.ForegroundTimeout = min(max(v.ForegroundTimeout, 1), maxTimeout)
	v.KeepFinished = min(max(v.KeepFinished, 1), maxKeep)

	var project struct {
		ForegroundTimeout *int `json:"foregroundTimeout"`
	}
	//nolint:gosec // The caller supplies the project directory to read its settings.
	data, err = os.ReadFile(filepath.Join(cwd, ".pi", "pig-background.json"))
	if err == nil {
		if json.Unmarshal(data, &project) == nil && project.ForegroundTimeout != nil {
			v.ForegroundTimeout = min(v.ForegroundTimeout, max(*project.ForegroundTimeout, 1))
		}
	}

	return v
}
