package piglincore

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/8-six/piglin/extensions/pig-kit/atomicfile"
	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// settingsFile is <agentDir>/piglin/settings.json. A zero value is the default.
type settingsFile struct {
	ToolLines     int   `json:"toolLines,omitempty"`
	ThinkingLines int   `json:"thinkingLines,omitempty"`
	GitMarks      *bool `json:"gitMarks,omitempty"`
	HelpStatus    *bool `json:"helpStatus,omitempty"`
	ToastSeconds  int   `json:"toastSeconds,omitempty"`
	GitSeconds    int   `json:"gitSeconds,omitempty"`

	WorkingAnimation string `json:"workingAnimation,omitempty"`
	WorkingLabel     string `json:"workingLabel,omitempty"`

	ImageBlocks *bool  `json:"imageBlocks,omitempty"`
	ToolBlocks  string `json:"toolBlocks,omitempty"`
	ContextGrid string `json:"contextGrid,omitempty"`

	// The quota sections of the frontend's Piglin tab, and LiveUsage, which the live state heeds.
	QuotaCredits   *bool `json:"quotaCredits,omitempty"`
	QuotaModels    *bool `json:"quotaModels,omitempty"`
	QuotaHistory   *bool `json:"quotaHistory,omitempty"`
	QuotaAnalytics *bool `json:"quotaAnalytics,omitempty"`
	LiveUsage      *bool `json:"liveUsage,omitempty"`

	// PinnedModels is written by the frontend; kept so a rewrite does not drop it.
	PinnedModels []string `json:"pinnedModels,omitempty"`
}

const (
	settingsMode    = 0o600
	settingsDirMode = 0o750
)

// settingsPath is piglin's settings file, or "" when PiG's agent directory is unknown.
func settingsPath() string {
	dir, err := sdk.AgentDir()
	if err != nil || dir == "" {
		return ""
	}

	return filepath.Join(dir, "piglin", "settings.json")
}

// readSettings returns the file's settings; a missing or broken file is the defaults.
func readSettings(path string) settingsFile {
	var s settingsFile

	data, err := os.ReadFile(path) //nolint:gosec // piglin's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &s) // malformed input keeps the zero value
	}

	return s
}

// writeSettings replaces the file whole, through a temporary file, so the frontend never reads half of it.
func writeSettings(path string, s settingsFile) error {
	err := atomicfile.CheckJSON(path)
	if err != nil {
		return err
	}

	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(path), settingsDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}

	return atomicfile.Write(path, append(data, '\n'), settingsMode)
}

// gitInterval is how often the working tree is looked at.
func (s settingsFile) gitInterval() time.Duration {
	if s.GitSeconds <= 0 {
		return defaultGit * time.Second
	}

	return time.Duration(s.GitSeconds) * time.Second
}

const (
	defaultLines = 10
	defaultToast = 5
	defaultGit   = 3
	boolOn       = "on"
	boolOff      = "off"
	styleCompact = "compact"
)
