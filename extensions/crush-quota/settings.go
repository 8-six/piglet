package crushquota

import (
	"encoding/json"
	"os"
	"path/filepath"
	"time"

	"github.com/Pi-in-Go/PiG/extensions/sdk"
)

// quotaSettings defaults to no network when a file or key is missing or zero.
type quotaSettings struct {
	Fetch       bool `json:"quotaFetch"`
	OpenRouter  bool `json:"quotaOpenRouter"`
	Anthropic   bool `json:"quotaAnthropic"`
	Kimi        bool `json:"quotaKimi"`
	Zai         bool `json:"quotaZai"`
	Synthetic   bool `json:"quotaSynthetic"`
	Grok        bool `json:"quotaGrok"`
	Ollama      bool `json:"quotaOllama"`
	OpenCodeGo  bool `json:"quotaOpenCodeGo"`
	CommandCode bool `json:"quotaCommandCode"`
	Minutes     int  `json:"quotaMinutes"`
}

// Interval is the time between two fetches of one provider: the quotaMinutes setting, or the default when it is unset
// or below the minimum.
func (q quotaSettings) Interval() time.Duration { return Interval(q.Minutes) }

// enabled reports whether the setting of provider is on; an unknown provider is never enabled.
func (q quotaSettings) enabled(provider string) bool {
	for _, src := range sources() {
		if src.id == provider {
			return src.enabled(q)
		}
	}

	return false
}

// settingsPath is the settings file, "" when the agent directory is unknown.
func settingsPath() string {
	dir, err := sdk.AgentDir()
	if err != nil || dir == "" {
		return ""
	}

	return filepath.Join(dir, "pig-crush", "settings.json")
}

// readQuotaSettings returns the settings of the settings file; a missing or broken file is the defaults.
func readQuotaSettings() quotaSettings {
	path := settingsPath()
	if path == "" {
		return quotaSettings{}
	}

	return readQuotaSettingsAt(path)
}

// readQuotaSettingsAt reads the settings file at path; a missing or broken file gives the defaults.
func readQuotaSettingsAt(path string) quotaSettings {
	var q quotaSettings

	data, err := os.ReadFile(path) //nolint:gosec // pig-crush's own settings file
	if err == nil {
		_ = json.Unmarshal(data, &q) // malformed input keeps the zero value
	}

	return q
}
