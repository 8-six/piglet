package pigquota

import (
	"os"
	"testing"
)

func TestReadQuotaSettingsAt_DefaultsToNoNetwork(t *testing.T) {
	t.Parallel()

	path := t.TempDir() + "/settings.json"

	missing := readQuotaSettingsAt(path)
	if missing != (quotaSettings{}) || !missing.ShowStatus() || settingsPath("") != "" {
		t.Error("a missing file turns no fetch on and keeps the status line")
	}

	err := os.WriteFile(path, []byte(`{"kimi":true,"statusLine":false}`), 0o600)
	if got := readQuotaSettingsAt(path); err != nil || !got.Kimi || got.ShowStatus() {
		t.Errorf("settings = %+v, %v", got, err)
	}
}
