package crush

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// settingsFile is pig-crush's settings file, <agentDir>/pig-crush/settings.json; the frontend reads it as
// frontend/settings.Settings and applies a change within half a second. A missing key or a zero value is the default.
type settingsFile struct {
	ToolLines     int    `json:"toolLines,omitempty"`
	ThinkingLines int    `json:"thinkingLines,omitempty"`
	Sidebar       string `json:"sidebar,omitempty"`
	SidebarWidth  int    `json:"sidebarWidth,omitempty"`
	GitMarks      *bool  `json:"gitMarks,omitempty"`
	HelpStatus    *bool  `json:"helpStatus,omitempty"`
	ToastSeconds  int    `json:"toastSeconds,omitempty"`
	GitSeconds    int    `json:"gitSeconds,omitempty"`

	WorkingAnimation string `json:"workingAnimation,omitempty"`
	WorkingLabel     string `json:"workingLabel,omitempty"`

	SidebarContrast string `json:"sidebarContrast,omitempty"`
	UsageStyle      string `json:"usageStyle,omitempty"`

	ThemeSwatches *bool  `json:"themeSwatches,omitempty"`
	ImageBlocks   *bool  `json:"imageBlocks,omitempty"`
	ToolBlocks    string `json:"toolBlocks,omitempty"`
	ContextGrid   string `json:"contextGrid,omitempty"`

	// The quota settings of the frontend's Crush tab; the quota package reads QuotaFetch and QuotaMinutes, crush
	// LiveUsage.
	QuotaOpenRouter *bool `json:"quotaOpenRouter,omitempty"`
	QuotaAnthropic  *bool `json:"quotaAnthropic,omitempty"`

	QuotaKimi        *bool `json:"quotaKimi,omitempty"`
	QuotaZai         *bool `json:"quotaZai,omitempty"`
	QuotaSynthetic   *bool `json:"quotaSynthetic,omitempty"`
	QuotaGrok        *bool `json:"quotaGrok,omitempty"`
	QuotaOllama      *bool `json:"quotaOllama,omitempty"`
	QuotaOpenCodeGo  *bool `json:"quotaOpenCodeGo,omitempty"`
	QuotaCommandCode *bool `json:"quotaCommandCode,omitempty"`

	QuotaFetch     *bool `json:"quotaFetch,omitempty"`
	QuotaMinutes   int   `json:"quotaMinutes,omitempty"`
	QuotaCredits   *bool `json:"quotaCredits,omitempty"`
	QuotaModels    *bool `json:"quotaModels,omitempty"`
	QuotaHistory   *bool `json:"quotaHistory,omitempty"`
	QuotaAnalytics *bool `json:"quotaAnalytics,omitempty"`
	LiveUsage      *bool `json:"liveUsage,omitempty"`

	// PinnedModels is written by the frontend's model overlay; it is kept here so a rewrite of the file does not drop
	// it.
	PinnedModels []string `json:"pinnedModels,omitempty"`
}

const settingsMode = 0o600

// settingsPath is pig-crush's settings file, or "" when PiG's agent directory is unknown.
func settingsPath() string {
	dir, err := sdk.AgentDir()
	if err != nil || dir == "" {
		return ""
	}

	return filepath.Join(dir, "pig-crush", "settings.json")
}

// readSettings returns the file's settings; a missing or broken file is the defaults.
func readSettings(path string) settingsFile {
	var s settingsFile

	data, err := os.ReadFile(path) //nolint:gosec // pig-crush's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &s) // malformed input keeps the zero value
	}

	return s
}

// writeSettings replaces the file whole, through a temporary file, so the frontend never reads half of it.
func writeSettings(path string, s settingsFile) error {
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return fmt.Errorf("encode settings: %w", err)
	}

	err = os.MkdirAll(filepath.Dir(path), liveDirMode)
	if err != nil {
		return fmt.Errorf("create %s: %w", filepath.Dir(path), err)
	}

	tmp := path + ".tmp"

	err = os.WriteFile(tmp, append(data, '\n'), settingsMode)
	if err != nil {
		return fmt.Errorf("write %s: %w", tmp, err)
	}

	err = os.Rename(tmp, path)
	if err != nil {
		return fmt.Errorf("replace %s: %w", path, err)
	}

	return nil
}

// gitInterval is how often the working tree is looked at.
func (s settingsFile) gitInterval() time.Duration {
	if s.GitSeconds <= 0 {
		return defaultGit * time.Second
	}

	return time.Duration(s.GitSeconds) * time.Second
}
