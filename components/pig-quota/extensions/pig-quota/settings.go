package pigquota

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// quotaSettings are the keys of the settings file. Every fetch is off when its key or the file is missing.
type quotaSettings struct {
	Codex       bool  `json:"codex"`
	OpenKodo    bool  `json:"openkodo"`
	OpenRouter  bool  `json:"openrouter"`
	Anthropic   bool  `json:"anthropic"`
	Kimi        bool  `json:"kimi"`
	Zai         bool  `json:"zai"`
	Synthetic   bool  `json:"synthetic"`
	Grok        bool  `json:"grok"`
	Ollama      bool  `json:"ollama"`
	OpenCodeGo  bool  `json:"opencodeGo"`
	CommandCode bool  `json:"commandCode"`
	Minutes     int   `json:"minutes"`
	StatusLine  *bool `json:"statusLine"`
}

// Interval is the time between two fetches of one provider: the minutes setting, or the default when it is unset or
// below the minimum.
func (q quotaSettings) Interval() time.Duration { return Interval(q.Minutes) }

// ShowStatus reports whether the windows show in PiG's status line; on unless the file turns it off.
func (q quotaSettings) ShowStatus() bool { return q.StatusLine == nil || *q.StatusLine }

// settingsPath is the settings file under agentDir, "" when the directory is unknown.
func settingsPath(agentDir string) string {
	if agentDir == "" {
		return ""
	}

	return filepath.Join(agentDir, "pig-quota", "settings.json")
}

// agentDir is PiG's agent directory, "" when unknown.
func agentDir() string {
	dir, err := sdk.AgentDir()
	if err != nil {
		return ""
	}

	return dir
}

// readQuotaSettings returns the settings of the settings file; a missing or broken file is the defaults.
func readQuotaSettings() quotaSettings { return readQuotaSettingsAt(settingsPath(agentDir())) }

// readQuotaSettingsAt reads the settings file at path; a missing or broken file gives the defaults.
func readQuotaSettingsAt(path string) quotaSettings {
	var q quotaSettings

	if path == "" {
		return q
	}

	data, err := os.ReadFile(path) //nolint:gosec // the extension's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &q) // malformed input keeps the zero value
	}

	return q
}
